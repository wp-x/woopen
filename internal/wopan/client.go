package wopan

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OpenListTeam/wopan-sdk-go"
)

const (
	DefaultRootFolderID  = "0"
	minAccessTokenLength = 16
)

// Client 联通云盘客户端封装
type Client struct {
	metaClient      *wopan.WoClient
	uploadClient    *wopan.WoClient
	metaHTTP        *http.Client
	uploadHTTP      *http.Client
	refreshToken    string
	accessToken     string
	rootFolderID    string
	defaultFamilyID string

	mu        sync.RWMutex
	metaMu    sync.Mutex
	uploadMu  sync.Mutex
	refreshMu sync.Mutex
	persistMu sync.Mutex

	// Token更新回调
	onTokenUpdate func(refreshToken, accessToken string)
}

// NewClient 创建联通云盘客户端
func NewClient(refreshToken string) *Client {
	return &Client{
		refreshToken: refreshToken,
	}
}

// SetTokenUpdateCallback 设置Token更新回调
func (c *Client) SetTokenUpdateCallback(callback func(refreshToken, accessToken string)) {
	c.mu.Lock()
	c.onTokenUpdate = callback
	c.mu.Unlock()
}

// SetRootFolderID 设置根文件夹ID
func (c *Client) SetRootFolderID(rootFolderID string) {
	c.mu.Lock()
	c.rootFolderID = rootFolderID
	c.mu.Unlock()
}

// SetAccessToken 设置AccessToken（非空时必须满足 SDK AES 密钥最小长度 16）
func (c *Client) SetAccessToken(accessToken string) {
	if !isValidSDKAccessToken(accessToken) {
		log.Printf("[wopan] 忽略长度不足 %d 的无效 access_token", minAccessTokenLength)
		return
	}
	c.mu.Lock()
	c.accessToken = accessToken
	c.mu.Unlock()
}

func isValidSDKAccessToken(token string) bool {
	return token == "" || len(token) >= minAccessTokenLength
}

func newMetaHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
	}
}

func newUploadHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          32,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
		},
	}
}

// Init 初始化个人云客户端，并加载创建目录所需的默认家庭空间 ID。
func (c *Client) Init() error {
	accessToken, refreshToken := c.getTokens()
	rootFolderID := c.getRootFolderID()
	if refreshToken == "" && accessToken == "" {
		return fmt.Errorf("refresh_token 和 access_token 不能同时为空")
	}
	return c.Reconfigure(refreshToken, accessToken, rootFolderID)
}

// Reconfigure 原子重建并替换内部 SDK 客户端与根路径，保持外部持有的单实例不变。
func (c *Client) Reconfigure(refreshToken, accessToken, rootFolderID string) error {
	if accessToken != "" && !isValidSDKAccessToken(accessToken) {
		return fmt.Errorf("access_token 长度不足 %d 位", minAccessTokenLength)
	}

	if refreshToken == "" && accessToken == "" {
		c.mu.Lock()
		oldMetaHTTP := c.metaHTTP
		oldUploadHTTP := c.uploadHTTP
		c.metaClient = nil
		c.uploadClient = nil
		c.metaHTTP = nil
		c.uploadHTTP = nil
		c.refreshToken = ""
		c.accessToken = ""
		c.rootFolderID = rootFolderID
		c.defaultFamilyID = ""
		c.mu.Unlock()
		closeIdleHTTP(oldMetaHTTP, oldUploadHTTP)
		return nil
	}

	bundle, refreshed, err := c.buildAndInitBundle(accessToken, refreshToken)
	if err != nil {
		return err
	}

	// 切换回调到正式运行态处理器
	bundle.metaClient.OnRefreshToken(c.onSDKRefresh)
	bundle.uploadClient.OnRefreshToken(c.onSDKRefresh)

	c.mu.Lock()
	oldMetaHTTP := c.metaHTTP
	oldUploadHTTP := c.uploadHTTP
	c.metaClient = bundle.metaClient
	c.uploadClient = bundle.uploadClient
	c.metaHTTP = bundle.metaHTTP
	c.uploadHTTP = bundle.uploadHTTP
	c.accessToken = bundle.accessToken
	c.refreshToken = bundle.refreshToken
	c.rootFolderID = rootFolderID
	c.defaultFamilyID = bundle.defaultFamilyID
	c.mu.Unlock()

	closeIdleHTTP(oldMetaHTTP, oldUploadHTTP)

	if refreshed {
		c.persistTokens(bundle.refreshToken, bundle.accessToken)
	}
	return nil
}

type sdkBundle struct {
	metaClient      *wopan.WoClient
	uploadClient    *wopan.WoClient
	metaHTTP        *http.Client
	uploadHTTP      *http.Client
	accessToken     string
	refreshToken    string
	defaultFamilyID string
}

func closeIdleHTTP(clients ...*http.Client) {
	for _, hc := range clients {
		if hc != nil {
			hc.CloseIdleConnections()
		}
	}
}

func (c *Client) buildAndInitBundle(origAccess, origRefresh string) (*sdkBundle, bool, error) {
	var stateMu sync.Mutex
	curAccess := origAccess
	curRefresh := origRefresh
	refreshed := false

	stagingCallback := func(newAccess, newRefresh string) {
		stateMu.Lock()
		if newAccess != "" && isValidSDKAccessToken(newAccess) {
			curAccess = newAccess
		}
		if newRefresh != "" {
			curRefresh = newRefresh
		}
		refreshed = true
		stateMu.Unlock()
	}

	getStageTokens := func() (string, string) {
		stateMu.Lock()
		defer stateMu.Unlock()
		return curAccess, curRefresh
	}

	metaHTTP := newMetaHTTPClient()
	metaClient := buildSDKClientWithHTTP(origAccess, origRefresh, metaHTTP, stagingCallback)

	if err := initSingleSDKClient(metaClient, getStageTokens); err != nil {
		// 仅在首次初始化、原始 accessToken 为空且刷新返回 8005 时，使用独立临时客户端尝试 UUID AccessToken 兼容回退。
		if origAccess == "" && origRefresh != "" && strings.Contains(err.Error(), "8005") {
			metaHTTP.CloseIdleConnections()
			return c.initFallbackAccessTokenBundle(origRefresh, err)
		}
		metaHTTP.CloseIdleConnections()
		return nil, false, err
	}

	var familyID string
	err := safeSDKCall(func() error {
		data, callErr := metaClient.FamilyUserCurrentEncode()
		if callErr != nil {
			return callErr
		}
		familyID = strconv.Itoa(data.DefaultHomeId)
		return nil
	})
	if err != nil {
		metaHTTP.CloseIdleConnections()
		return nil, false, fmt.Errorf("获取默认家庭空间ID失败: %w", err)
	}

	finalAccess, finalRefresh := getStageTokens()
	uploadHTTP := newUploadHTTPClient()
	uploadClient := buildSDKClientWithHTTP(finalAccess, finalRefresh, uploadHTTP, stagingCallback)
	if err := initSingleSDKClient(uploadClient, getStageTokens); err != nil {
		metaHTTP.CloseIdleConnections()
		uploadHTTP.CloseIdleConnections()
		return nil, false, err
	}

	finalAccess, finalRefresh = getStageTokens()
	syncTokensToSDK(metaClient, finalAccess, finalRefresh)
	syncTokensToSDK(uploadClient, finalAccess, finalRefresh)

	return &sdkBundle{
		metaClient:      metaClient,
		uploadClient:    uploadClient,
		metaHTTP:        metaHTTP,
		uploadHTTP:      uploadHTTP,
		accessToken:     finalAccess,
		refreshToken:    finalRefresh,
		defaultFamilyID: familyID,
	}, refreshed, nil
}

func (c *Client) initFallbackAccessTokenBundle(candidateToken string, refreshErr error) (*sdkBundle, bool, error) {
	if !isValidSDKAccessToken(candidateToken) {
		return nil, false, fmt.Errorf("初始化客户端数据失败: %w", refreshErr)
	}

	verifyHTTP := newMetaHTTPClient()
	verifyClient := buildSDKClientWithHTTP(candidateToken, "", verifyHTTP, nil)
	verifyErr := safeSDKCall(func() error {
		_, err := verifyClient.AppQueryUser()
		return err
	})
	verifyHTTP.CloseIdleConnections()
	if verifyErr != nil {
		return nil, false, fmt.Errorf("初始化客户端数据失败（Refresh Token 和 Access Token 均不可用）: refresh=%w; access=%v", refreshErr, verifyErr)
	}

	// 验证通过后以纯 AccessToken 重新初始化 meta/upload 客户端
	metaHTTP := newMetaHTTPClient()
	metaClient := buildSDKClientWithHTTP(candidateToken, "", metaHTTP, nil)
	if err := safeSDKCall(func() error { return metaClient.InitData() }); err != nil {
		metaHTTP.CloseIdleConnections()
		return nil, false, fmt.Errorf("初始化客户端数据失败: %w", err)
	}

	var familyID string
	if err := safeSDKCall(func() error {
		data, callErr := metaClient.FamilyUserCurrentEncode()
		if callErr != nil {
			return callErr
		}
		familyID = strconv.Itoa(data.DefaultHomeId)
		return nil
	}); err != nil {
		metaHTTP.CloseIdleConnections()
		return nil, false, fmt.Errorf("获取默认家庭空间ID失败: %w", err)
	}

	uploadHTTP := newUploadHTTPClient()
	uploadClient := buildSDKClientWithHTTP(candidateToken, "", uploadHTTP, nil)
	if err := safeSDKCall(func() error { return uploadClient.InitData() }); err != nil {
		metaHTTP.CloseIdleConnections()
		uploadHTTP.CloseIdleConnections()
		return nil, false, fmt.Errorf("初始化客户端数据失败: %w", err)
	}

	return &sdkBundle{
		metaClient:      metaClient,
		uploadClient:    uploadClient,
		metaHTTP:        metaHTTP,
		uploadHTTP:      uploadHTTP,
		accessToken:     candidateToken,
		refreshToken:    "",
		defaultFamilyID: familyID,
	}, true, nil
}

func buildSDKClientWithHTTP(accessToken, refreshToken string, httpClient *http.Client, onRefresh func(accessToken, refreshToken string)) *wopan.WoClient {
	var client *wopan.WoClient
	if refreshToken != "" {
		client = wopan.DefaultWithRefreshToken(refreshToken)
	} else {
		client = wopan.DefaultWithAccessToken(accessToken)
	}
	if httpClient != nil {
		client.SetHttpClient(httpClient)
	}
	if accessToken != "" && isValidSDKAccessToken(accessToken) {
		client.SetAccessToken(accessToken)
	}
	if onRefresh != nil {
		client.OnRefreshToken(onRefresh)
	}
	return client
}

func initSingleSDKClient(client *wopan.WoClient, getTokens func() (string, string)) error {
	accessToken, refreshToken := getTokens()
	syncTokensToSDK(client, accessToken, refreshToken)
	err := safeSDKCall(func() error { return client.InitData() })
	if err == nil {
		return nil
	}
	if isLoginFailed(err) && accessToken != "" && refreshToken != "" {
		if refreshErr := safeSDKCall(func() error { return client.RefreshToken() }); refreshErr != nil {
			return fmt.Errorf("初始化客户端数据失败: %w", refreshErr)
		}
		curAccess, curRefresh := getTokens()
		syncTokensToSDK(client, curAccess, curRefresh)
		if retryErr := safeSDKCall(func() error { return client.InitData() }); retryErr != nil {
			return fmt.Errorf("初始化客户端数据失败: %w", retryErr)
		}
		return nil
	}
	return fmt.Errorf("初始化客户端数据失败: %w", err)
}

func syncTokensToSDK(client *wopan.WoClient, accessToken, refreshToken string) {
	if client == nil {
		return
	}
	curAccess, curRefresh := client.GetToken()
	if accessToken != curAccess && isValidSDKAccessToken(accessToken) {
		client.SetAccessToken(accessToken)
	}
	if refreshToken != curRefresh {
		client.SetRefreshToken(refreshToken)
	}
}

func (c *Client) onSDKRefresh(accessToken, refreshToken string) {
	c.mu.Lock()
	if accessToken != "" && isValidSDKAccessToken(accessToken) {
		c.accessToken = accessToken
	}
	// 上游未返回新 refresh_token 时保留现有值，禁止清空
	if refreshToken != "" {
		c.refreshToken = refreshToken
	}
	finalRefresh := c.refreshToken
	finalAccess := c.accessToken
	c.mu.Unlock()

	c.persistTokens(finalRefresh, finalAccess)
}

func (c *Client) persistTokens(refreshToken, accessToken string) {
	c.persistMu.Lock()
	defer c.persistMu.Unlock()

	c.mu.RLock()
	callback := c.onTokenUpdate
	c.mu.RUnlock()

	if callback != nil {
		callback(refreshToken, accessToken)
	}
}

// refreshIfNeeded 在运行期统一加锁刷新 Token，防止 meta/upload 并发互踢；
// 运行期绝不清空 refresh_token 或做 AccessToken 回退。
func (c *Client) refreshIfNeeded(client *wopan.WoClient, failedAccessToken string) error {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	curAccess, curRefresh := c.getTokens()
	if curAccess != "" && curAccess != failedAccessToken {
		c.syncClientTokens(client)
		return nil
	}
	if curRefresh == "" {
		return fmt.Errorf("刷新Token失败: 未配置 refresh_token")
	}

	c.syncClientTokens(client)
	if err := safeSDKCall(func() error { return client.RefreshToken() }); err != nil {
		return fmt.Errorf("刷新Token失败: %w", err)
	}
	// 将最新（且保留旧 refresh_token 的）令牌同步回 SDK 实例
	c.syncClientTokens(client)
	return nil
}

func (c *Client) getTokens() (string, string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.accessToken, c.refreshToken
}

func (c *Client) getRootFolderID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.rootFolderID
}

// RootFolderID 返回挂载使用的真实根目录 ID，默认与 OpenList 一样为 "0"。
func (c *Client) RootFolderID() string {
	if rootID := c.getRootFolderID(); rootID != "" {
		return rootID
	}
	return DefaultRootFolderID
}

func (c *Client) getDefaultFamilyID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.defaultFamilyID
}

func (c *Client) getMetaClient() (*wopan.WoClient, error) {
	c.mu.RLock()
	client := c.metaClient
	c.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("客户端未初始化")
	}
	return client, nil
}

func (c *Client) getUploadClient() (*wopan.WoClient, error) {
	c.mu.RLock()
	client := c.uploadClient
	c.mu.RUnlock()
	if client == nil {
		return nil, fmt.Errorf("客户端未初始化")
	}
	return client, nil
}

func (c *Client) syncClientTokens(client *wopan.WoClient) {
	accessToken, refreshToken := c.getTokens()
	syncTokensToSDK(client, accessToken, refreshToken)
}

// IsInitialized 检查客户端是否已初始化
func (c *Client) IsInitialized() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.metaClient != nil
}

// GetRefreshToken 获取当前的RefreshToken
func (c *Client) GetRefreshToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.refreshToken
}

// GetAccessToken 获取当前的AccessToken
func (c *Client) GetAccessToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.accessToken
}
