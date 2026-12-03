<template>
  <div class="settings-page">
    <!-- 4-Domain Segmented Tab Navigation -->
    <section class="settings-nav-bar">
      <BrutalSegmented
        v-model="activeTab"
        :options="tabOptions"
        block
      />
    </section>

    <!-- TAB 01: CLOUD & SECURITY -->
    <section v-if="activeTab === 'cloud'" class="domain-grid two-col">
      <!-- Cloud Token Card -->
      <div class="brutal-card stagger-item" style="--stagger-i: 0;">
        <div class="brutal-card-header dark">
          <span>01 // 联通云盘凭证连接</span>
          <span class="brutal-badge" :class="settings.initialized ? 'lime' : 'amber'">
            {{ settings.initialized ? '已连接 ONLINE' : '未连接 OFFLINE' }}
          </span>
        </div>

        <div class="brutal-card-body form-stack">
          <div>
            <label class="brutal-label" for="cloud-refresh">&gt; Refresh Token</label>
            <div class="secret-input-row">
              <input
                id="cloud-refresh"
                v-model="cloudForm.refresh_token"
                :type="reveal.refresh ? 'text' : 'password'"
                class="brutal-input"
                placeholder="从 pan.wo.cn 浏览器开发者工具获取"
              />
              <button type="button" class="eye-toggle" @click="reveal.refresh = !reveal.refresh">
                {{ reveal.refresh ? '隐藏' : '显示' }}
              </button>
            </div>
            <div class="brutal-field-tip">
              登录 <a href="https://pan.wo.cn" target="_blank" rel="noopener noreferrer">联通云盘</a> 后，在开发者工具 Network 中找到 <code>refresh_token</code>；若仅有一个 UUID，请填到下方 Access Token。
            </div>
          </div>

          <div>
            <label class="brutal-label" for="cloud-access">&gt; Access Token（可选 / 单 UUID 入口）</label>
            <div class="secret-input-row">
              <input
                id="cloud-access"
                v-model="cloudForm.access_token"
                :type="reveal.access ? 'text' : 'password'"
                class="brutal-input"
                placeholder="与 Refresh Token 搭配使用，或单独填入 UUID"
              />
              <button type="button" class="eye-toggle" @click="reveal.access = !reveal.access">
                {{ reveal.access ? '隐藏' : '显示' }}
              </button>
            </div>
            <div class="brutal-field-tip">
              Refresh Token 失效时系统也会自动按 Access Token 尝试连接；已脱敏的 <code>****</code> 占位串不会被写回覆盖。
            </div>
          </div>

          <div class="action-row">
            <button type="button" class="brutal-btn cyan" :disabled="testing" @click="testToken">
              {{ testing ? '测试中...' : '测试连接' }}
            </button>
            <button type="button" class="brutal-btn lime" :disabled="savingCloud" @click="saveCloudSettings">
              {{ savingCloud ? '保存中...' : '保存云盘配置' }}
            </button>
            <button
              v-if="settings.refresh_token"
              type="button"
              class="brutal-btn sm danger"
              :disabled="savingCloud"
              @click="requestClearCloudToken('refresh_token')"
            >
              清空 Refresh
            </button>
            <button
              v-if="settings.access_token"
              type="button"
              class="brutal-btn sm danger"
              :disabled="savingCloud"
              @click="requestClearCloudToken('access_token')"
            >
              清空 Access
            </button>
          </div>
        </div>
      </div>

      <!-- Admin Password Security Card -->
      <div class="brutal-card stagger-item" style="--stagger-i: 1;">
        <div class="brutal-card-header">
          <span>02 // 管理员登录密码</span>
          <span class="brutal-badge" :class="pwdLengthOk ? 'lime' : 'amber'">
            {{ pwdLengthOk ? '长度合格 (>=12)' : '至少 12 位' }}
          </span>
        </div>

        <div class="brutal-card-body form-stack">
          <div>
            <label class="brutal-label" for="pwd-old">&gt; 原密码</label>
            <input
              id="pwd-old"
              v-model="passwordForm.old_password"
              type="password"
              autocomplete="current-password"
              class="brutal-input"
              placeholder="输入当前管理员密码"
            />
          </div>

          <div>
            <label class="brutal-label" for="pwd-new">
              <span>&gt; 新密码</span>
              <span class="mono">{{ passwordForm.new_password.length }} / 12+</span>
            </label>
            <input
              id="pwd-new"
              v-model="passwordForm.new_password"
              type="password"
              autocomplete="new-password"
              class="brutal-input"
              placeholder="建议字母 + 数字 + 符号，不少于 12 位"
            />
          </div>

          <div>
            <label class="brutal-label" for="pwd-confirm">
              <span>&gt; 确认新密码</span>
              <span
                v-if="passwordForm.confirm_password"
                class="brutal-badge"
                :class="passwordForm.new_password === passwordForm.confirm_password ? 'green' : 'red'"
              >
                {{ passwordForm.new_password === passwordForm.confirm_password ? '一致' : '不一致' }}
              </span>
            </label>
            <input
              id="pwd-confirm"
              v-model="passwordForm.confirm_password"
              type="password"
              autocomplete="new-password"
              class="brutal-input"
              placeholder="再次输入新密码"
            />
          </div>

          <div class="action-row">
            <button type="button" class="brutal-btn danger" :disabled="updatingPwd" @click="updatePassword">
              {{ updatingPwd ? '更新中...' : '修改管理员密码' }}
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- TAB 02: WEBDAV & DIRECT ANTI-LEECH -->
    <section v-else-if="activeTab === 'webdav'" class="domain-grid two-col">
      <!-- WebDAV Card -->
      <div class="brutal-card stagger-item" style="--stagger-i: 0;">
        <div class="brutal-card-header dark">
          <span>01 // WebDAV 协议挂载</span>
          <span class="brutal-badge" :class="webdavForm.webdav_enabled ? 'lime' : 'muted'">
            {{ webdavForm.webdav_enabled ? 'ENABLED' : 'DISABLED' }}
          </span>
        </div>

        <div class="brutal-card-body form-stack">
          <div class="toggle-row">
            <div>
              <div class="brutal-label" style="margin-bottom: 2px;">&gt; 启用 WebDAV 服务</div>
              <div class="brutal-field-tip" style="margin-top: 0;">关闭后 /dav/ 挂载入口立即不可访问。</div>
            </div>
            <div class="brutal-toggle" @click="webdavForm.webdav_enabled = !webdavForm.webdav_enabled">
              <div class="brutal-toggle-track" :class="{ on: webdavForm.webdav_enabled }">
                <div class="brutal-toggle-thumb"></div>
              </div>
            </div>
          </div>

          <template v-if="webdavForm.webdav_enabled">
            <div class="two-col-fields">
              <div>
                <label class="brutal-label" for="dav-user">&gt; WebDAV 账号</label>
                <input id="dav-user" v-model="webdavForm.webdav_username" type="text" class="brutal-input" placeholder="admin" />
              </div>
              <div>
                <label class="brutal-label" for="dav-pwd">
                  <span>&gt; 独立密码</span>
                  <span v-if="webdavPasswordSet" class="brutal-badge cyan">已设置</span>
                </label>
                <input
                  id="dav-pwd"
                  v-model="webdavForm.webdav_password"
                  type="password"
                  class="brutal-input"
                  :placeholder="webdavPasswordSet ? '已设置，留空则不修改' : '留空则沿用后台管理员密码'"
                />
              </div>
            </div>

            <div class="toggle-row">
              <div>
                <div class="brutal-label" style="margin-bottom: 2px;">&gt; 只读挂载模式</div>
                <div class="brutal-field-tip" style="margin-top: 0;">禁止上传/删除/重命名，挂载更稳定不易卡顿。</div>
              </div>
              <div class="brutal-toggle" @click="webdavForm.webdav_readonly = !webdavForm.webdav_readonly">
                <div class="brutal-toggle-track" :class="{ on: webdavForm.webdav_readonly }">
                  <div class="brutal-toggle-thumb"></div>
                </div>
              </div>
            </div>
          </template>

          <div class="action-row">
            <button type="button" class="brutal-btn lime" :disabled="savingWebdav" @click="saveWebdavSettings">
              {{ savingWebdav ? '保存中...' : '保存 WebDAV 设置' }}
            </button>
            <button
              v-if="webdavPasswordSet"
              type="button"
              class="brutal-btn sm danger"
              :disabled="savingWebdav"
              @click="requestClearWebdavPassword"
            >
              清空独立密码
            </button>
          </div>

          <!-- Mount URL & OS Commands -->
          <div v-if="webdavForm.webdav_enabled" class="mount-guide-box">
            <div class="mount-url-row">
              <div class="mono mount-url-val">{{ webdavUrl }}</div>
              <button
                type="button"
                class="shortlink-pill"
                :class="{ 'is-copied': copiedKey === 'dav-url' }"
                @click="copySnippet('dav-url', webdavUrl, 'WebDAV 地址')"
              >
                <span class="copy-idle">复制地址</span>
                <span class="copy-done">✓ COPIED</span>
              </button>
            </div>

            <BrutalSegmented
              v-model="mountOS"
              size="sm"
              :options="[
                { value: 'mac', label: 'macOS' },
                { value: 'win', label: 'Windows' },
                { value: 'linux', label: 'Linux' }
              ]"
            />

            <div class="os-cmd-box mono">
              <template v-if="mountOS === 'mac'">
                <div>Finder → <strong>Command + K</strong> → 输入上方挂载地址 → 使用 Basic Auth 账号 <strong>{{ webdavForm.webdav_username || 'admin' }}</strong> 登录。</div>
              </template>
              <template v-else-if="mountOS === 'win'">
                <div class="cmd-line">
                  <code>{{ winMountCmd }}</code>
                  <button
                    type="button"
                    class="shortlink-pill"
                    :class="{ 'is-copied': copiedKey === 'cmd-win' }"
                    @click="copySnippet('cmd-win', winMountCmd, 'Windows 挂载命令')"
                  >
                    <span class="copy-idle">复制</span>
                    <span class="copy-done">✓ OK</span>
                  </button>
                </div>
              </template>
              <template v-else>
                <div class="cmd-line">
                  <code>{{ linuxMountCmd }}</code>
                  <button
                    type="button"
                    class="shortlink-pill"
                    :class="{ 'is-copied': copiedKey === 'cmd-linux' }"
                    @click="copySnippet('cmd-linux', linuxMountCmd, 'Linux 挂载命令')"
                  >
                    <span class="copy-idle">复制</span>
                    <span class="copy-done">✓ OK</span>
                  </button>
                </div>
              </template>
            </div>
          </div>
        </div>
      </div>

      <!-- Direct Anti-Leech Card -->
      <div class="brutal-card stagger-item" style="--stagger-i: 1;">
        <div class="brutal-card-header">
          <span>02 // 直连防盗链与限流 (/f/)</span>
          <span class="brutal-badge cyan">ANTI-LEECH</span>
        </div>

        <div class="brutal-card-body form-stack">
          <div>
            <label class="brutal-label" for="direct-ref">&gt; Referer 白名单域名</label>
            <textarea
              id="direct-ref"
              v-model="directForm.direct_referer_whitelist"
              rows="2"
              class="brutal-textarea"
              placeholder="逗号分隔域名，如 example.com,blog.foo.com；留空=不限制"
            ></textarea>
            <div class="brutal-field-tip">仅限白名单域名及子域名嵌入直连资源，留空则不限制来源。</div>
          </div>

          <div class="toggle-row">
            <div>
              <div class="brutal-label" style="margin-bottom: 2px;">&gt; 允许空 Referer</div>
              <div class="brutal-field-tip" style="margin-top: 0;">兼容浏览器直开、微信/QQ 或 <code>no-referrer</code> 标签，建议开启。</div>
            </div>
            <div
              class="brutal-toggle"
              @click="directForm.direct_allow_empty_referer = !directForm.direct_allow_empty_referer"
            >
              <div class="brutal-toggle-track" :class="{ on: directForm.direct_allow_empty_referer }">
                <div class="brutal-toggle-thumb"></div>
              </div>
            </div>
          </div>

          <div>
            <label class="brutal-label" for="direct-rate">&gt; 每 IP 请求限速（次/分钟，0=不限速）</label>
            <input
              id="direct-rate"
              v-model.number="directForm.direct_rate_limit"
              type="number"
              min="0"
              max="100000"
              class="brutal-input"
            />
          </div>

          <div class="toggle-row">
            <div>
              <div class="brutal-label" style="margin-bottom: 2px;">&gt; 拦截时返回占位提示图</div>
              <div class="brutal-field-tip" style="margin-top: 0;">防盗链拦截时返回一张直观的提示图，便于快速定位外链原因。</div>
            </div>
            <div
              class="brutal-toggle"
              @click="directForm.direct_reject_placeholder = !directForm.direct_reject_placeholder"
            >
              <div class="brutal-toggle-track" :class="{ on: directForm.direct_reject_placeholder }">
                <div class="brutal-toggle-thumb"></div>
              </div>
            </div>
          </div>

          <div class="action-row">
            <button type="button" class="brutal-btn lime" :disabled="savingDirect" @click="saveDirectSettings">
              {{ savingDirect ? '保存中...' : '保存直连防盗链设置' }}
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- TAB 03: MONITOR, NOTIFY & AUDIT LOGS -->
    <section v-else-if="activeTab === 'monitor'" class="monitor-stack">
      <div class="domain-grid two-col">
        <!-- Monitor Health Card -->
        <div class="brutal-card stagger-item" style="--stagger-i: 0;">
          <div class="brutal-card-header dark">
            <span>01 // 账号健康巡检守护</span>
            <span class="brutal-badge" :class="monitorStatus.running ? 'lime' : 'muted'">
              {{ monitorStatus.running ? 'RUNNING' : 'STOPPED' }}
            </span>
          </div>

          <div class="brutal-card-body form-stack">
            <div class="toggle-row">
              <div>
                <div class="brutal-label" style="margin-bottom: 2px;">&gt; 启用定时监控</div>
                <div class="brutal-field-tip" style="margin-top: 0;">按周期自动检测云盘 Token 可用性。</div>
              </div>
              <div class="brutal-toggle" @click="monitorForm.monitor_enabled = !monitorForm.monitor_enabled">
                <div class="brutal-toggle-track" :class="{ on: monitorForm.monitor_enabled }">
                  <div class="brutal-toggle-thumb"></div>
                </div>
              </div>
            </div>

            <div>
              <span class="brutal-label">&gt; 巡检周期</span>
              <div class="interval-row">
                <input
                  v-model.number="intervalValue"
                  type="number"
                  min="1"
                  max="999"
                  class="brutal-input"
                  style="width: 110px;"
                />
                <select v-model.number="intervalUnit" class="brutal-select" style="width: 110px;">
                  <option :value="60">分钟</option>
                  <option :value="3600">小时</option>
                  <option :value="86400">天</option>
                </select>
              </div>
            </div>

            <div class="monitor-terminal mono">
              <div class="term-row">
                <span>TOKEN 状态</span>
                <span class="brutal-badge" :class="!settings.initialized ? 'muted' : monitorStatus.status?.token_valid ? 'lime' : 'red'">
                  {{ !settings.initialized ? '未配置 UNSET' : monitorStatus.status?.token_valid ? '有效 VALID' : '失效 INVALID' }}
                </span>
              </div>
              <div v-if="monitorStatus.status?.last_check_at" class="term-row">
                <span>上次巡检</span>
                <span>{{ formatTime(monitorStatus.status.last_check_at) }}</span>
              </div>
              <div v-if="monitorStatus.status?.last_error" class="term-err">
                ERR: {{ monitorStatus.status.last_error }}
              </div>
            </div>

            <div class="action-row">
              <button type="button" class="brutal-btn cyan" :disabled="checking" @click="checkNow">
                {{ checking ? '巡检中...' : '立即检查' }}
              </button>
              <button type="button" class="brutal-btn lime" :disabled="savingMonitor" @click="saveMonitorSettings">
                {{ savingMonitor ? '保存中...' : '保存监控设置' }}
              </button>
            </div>
          </div>
        </div>

        <!-- 10-Channel Notification Card -->
        <div class="brutal-card stagger-item" style="--stagger-i: 1;">
          <div class="brutal-card-header">
            <span>02 // 告警推送渠道 (10 渠道)</span>
            <span class="brutal-badge" :class="monitorForm.notify_enabled ? 'lime' : 'muted'">
              {{ monitorForm.notify_enabled ? '通知开启' : '通知关闭' }}
            </span>
          </div>

          <div class="brutal-card-body form-stack">
            <div class="toggle-row">
              <div>
                <div class="brutal-label" style="margin-bottom: 2px;">&gt; 启用失效告警推送</div>
                <div class="brutal-field-tip" style="margin-top: 0;">Token 失效时自动通过下方默认渠道告警。</div>
              </div>
              <div class="brutal-toggle" @click="monitorForm.notify_enabled = !monitorForm.notify_enabled">
                <div class="brutal-toggle-track" :class="{ on: monitorForm.notify_enabled }">
                  <div class="brutal-toggle-thumb"></div>
                </div>
              </div>
            </div>

            <div>
              <span class="brutal-label">&gt; 选择默认渠道</span>
              <div class="channel-grid">
                <button
                  v-for="ch in notifyChannels"
                  :key="ch.value"
                  type="button"
                  class="channel-chip mono"
                  :class="{ active: monitorForm.default_notify_channel === ch.value }"
                  @click="monitorForm.default_notify_channel = ch.value"
                >
                  {{ ch.label }}
                </button>
              </div>
            </div>

            <!-- Dynamic Channel Inputs -->
            <div class="channel-config-box">
              <template v-if="monitorForm.default_notify_channel === 'bark'">
                <label class="brutal-label">&gt; Bark URL (iOS)</label>
                <input v-model="monitorForm.bark_url" type="text" class="brutal-input" placeholder="https://api.day.app/xxxxx" />
              </template>
              <template v-else-if="monitorForm.default_notify_channel === 'serverchan'">
                <label class="brutal-label">&gt; Server 酱 SendKey</label>
                <input v-model="monitorForm.serverchan_key" type="password" class="brutal-input" placeholder="SCT..." />
              </template>
              <template v-else-if="monitorForm.default_notify_channel === 'telegram'">
                <div class="two-col-fields">
                  <div>
                    <label class="brutal-label">&gt; Bot Token</label>
                    <input v-model="monitorForm.telegram_bot_token" type="password" class="brutal-input" placeholder="123456:ABC..." />
                  </div>
                  <div>
                    <label class="brutal-label">&gt; Chat ID</label>
                    <input v-model="monitorForm.telegram_chat_id" type="text" class="brutal-input" placeholder="123456789" />
                  </div>
                </div>
              </template>
              <template v-else-if="monitorForm.default_notify_channel === 'pushplus'">
                <label class="brutal-label">&gt; PushPlus Token</label>
                <input v-model="monitorForm.pushplus_token" type="password" class="brutal-input" placeholder="Token" />
              </template>
              <template v-else-if="monitorForm.default_notify_channel === 'dingtalk'">
                <label class="brutal-label">&gt; 钉钉机器人 Webhook</label>
                <input v-model="monitorForm.dingtalk_webhook" type="text" class="brutal-input" placeholder="https://oapi.dingtalk.com/robot/send?access_token=..." />
                <div class="brutal-field-tip">开启加签时在末尾追加英文逗号与密钥：<code>webhook,SEC...</code></div>
              </template>
              <template v-else-if="monitorForm.default_notify_channel === 'wecom'">
                <label class="brutal-label">&gt; 企业微信群机器人 Webhook</label>
                <input v-model="monitorForm.wecom_webhook" type="text" class="brutal-input" placeholder="https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..." />
              </template>
              <template v-else-if="monitorForm.default_notify_channel === 'wecom_app'">
                <label class="brutal-label">&gt; 企业微信应用配置</label>
                <input v-model="monitorForm.wecom_app_config" type="password" class="brutal-input" placeholder="corpid,corpsecret,touser,agentid" />
                <div class="brutal-field-tip">格式：<code>corpid,corpsecret,touser,agentid</code>（touser 填 <code>@all</code> 发全员）。</div>
              </template>
              <template v-else-if="monitorForm.default_notify_channel === 'feishu'">
                <label class="brutal-label">&gt; 飞书机器人 Webhook</label>
                <input v-model="monitorForm.feishu_webhook" type="text" class="brutal-input" placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..." />
              </template>
              <template v-else-if="monitorForm.default_notify_channel === 'webhook'">
                <label class="brutal-label">&gt; 通用 Webhook URL</label>
                <input v-model="monitorForm.webhook_url" type="text" class="brutal-input" placeholder="https://example.com/hook" />
                <div class="brutal-field-tip">POST JSON：<code>{"title": "...", "message": "..."}</code></div>
              </template>
              <template v-else-if="monitorForm.default_notify_channel === 'pushdeer'">
                <label class="brutal-label">&gt; PushDeer PushKey</label>
                <input v-model="monitorForm.pushdeer_key" type="password" class="brutal-input" placeholder="PDU..." />
                <div class="brutal-field-tip">自建服务填：<code>https://自建地址/message/push,PushKey</code></div>
              </template>
            </div>

            <div class="action-row">
              <button type="button" class="brutal-btn cyan" :disabled="testingNotify" @click="testNotify">
                {{ testingNotify ? '发送中...' : '发送测试通知' }}
              </button>
              <button type="button" class="brutal-btn lime" :disabled="savingMonitor" @click="saveMonitorSettings">
                {{ savingMonitor ? '保存中...' : '保存通知设置' }}
              </button>
              <button
                type="button"
                class="brutal-btn sm danger"
                :disabled="savingMonitor"
                @click="requestClearNotifyChannel"
              >
                清空当前渠道
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- Full-Width Notification Audit Log -->
      <div class="brutal-card stagger-item" style="--stagger-i: 2;">
        <div class="brutal-card-header">
          <span>03 // 告警推送审计日志 ({{ notificationTotal }})</span>
          <div class="action-row">
            <button type="button" class="brutal-btn sm ghost" :disabled="loadingNotifications" @click="loadNotifications">
              刷新
            </button>
            <button
              type="button"
              class="brutal-btn sm danger"
              :disabled="clearingNotifications || notificationTotal === 0"
              @click="requestClearNotifications"
            >
              清空记录
            </button>
          </div>
        </div>

        <div v-if="notifications.length === 0" class="brutal-card-body">
          <div class="brutal-empty">
            <span class="brutal-empty-code">NO_AUDIT_LOGS</span>
            <div class="brutal-empty-title">暂无通知推送记录</div>
            <div class="brutal-empty-desc">点击上方「发送测试通知」或当 Token 状态变化时，推送审计日志将记录于此。</div>
          </div>
        </div>

        <div v-else class="log-table-wrap">
          <table class="brutal-table">
            <thead>
              <tr>
                <th style="width: 165px;">时间</th>
                <th style="width: 120px;">渠道</th>
                <th>消息内容</th>
                <th style="width: 84px;">状态</th>
                <th class="hide-mobile" style="width: 200px;">错误信息</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="log in notifications" :key="log.id || `${log.created_at}-${log.event_type}`">
                <td class="mono" style="font-size: 12px;">{{ formatTime(log.created_at) }}</td>
                <td>
                  <span class="brutal-badge cyan">{{ getChannelLabel(log.event_type) }}</span>
                </td>
                <td style="font-weight: 700;">{{ log.message }}</td>
                <td>
                  <span class="brutal-badge" :class="log.status === 'success' ? 'lime' : 'red'">
                    {{ log.status === 'success' ? '成功' : '失败' }}
                  </span>
                </td>
                <td class="hide-mobile mono err-col">{{ log.error_msg || '-' }}</td>
              </tr>
            </tbody>
          </table>

          <div v-if="notificationTotal > 10" class="log-pager">
            <span class="mono">第 {{ notificationPage }} / {{ Math.ceil(notificationTotal / 10) }} 页</span>
            <div class="action-row">
              <button
                type="button"
                class="brutal-btn sm ghost"
                :disabled="notificationPage <= 1"
                @click="changeNotificationPage(notificationPage - 1)"
              >
                上一页
              </button>
              <button
                type="button"
                class="brutal-btn sm ghost"
                :disabled="notificationPage >= Math.ceil(notificationTotal / 10)"
                @click="changeNotificationPage(notificationPage + 1)"
              >
                下一页
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- TAB 04: BRAND & LIVE MINI PREVIEW -->
    <section v-else class="domain-grid brand-split">
      <!-- Form -->
      <div class="brutal-card stagger-item" style="--stagger-i: 0;">
        <div class="brutal-card-header dark">
          <span>01 // 站点与登录终端外观定制</span>
          <span class="brutal-badge lime">REALTIME_SYNC</span>
        </div>

        <div class="brutal-card-body form-stack">
          <div class="two-col-fields">
            <div>
              <label class="brutal-label" for="site-title">&gt; 站点标题</label>
              <input id="site-title" v-model="siteForm.site_title" type="text" class="brutal-input" placeholder="WoOpen" />
            </div>
            <div>
              <label class="brutal-label" for="site-logo">&gt; 站点 Logo URL（可选）</label>
              <input id="site-logo" v-model="siteForm.site_logo" type="text" class="brutal-input" placeholder="https://..." />
            </div>
          </div>

          <div class="section-divider mono">LOGIN_TERMINAL // 登录名片区</div>

          <div class="two-col-fields">
            <div>
              <label class="brutal-label" for="login-user">&gt; 显示用户名</label>
              <input id="login-user" v-model="siteForm.login_username" type="text" class="brutal-input" placeholder="Administrator" />
            </div>
            <div>
              <label class="brutal-label" for="login-win">&gt; 窗口标题栏</label>
              <input id="login-win" v-model="siteForm.login_title" type="text" class="brutal-input" placeholder="WoOpen_Auth_v2.exe" />
            </div>
          </div>

          <div class="two-col-fields">
            <div>
              <label class="brutal-label" for="login-avatar">&gt; 头像字符或安全 URL</label>
              <input id="login-avatar" v-model="siteForm.login_avatar" type="text" class="brutal-input" placeholder="W 或 https://..." />
            </div>
            <div>
              <label class="brutal-label" for="login-sys">&gt; 巨型系统标题</label>
              <input id="login-sys" v-model="siteForm.login_system_name" type="text" class="brutal-input" placeholder="WOOPEN CLOUD SYSTEM" />
            </div>
          </div>

          <div class="two-col-fields">
            <div>
              <label class="brutal-label" for="login-role">&gt; 角色标签</label>
              <input id="login-role" v-model="siteForm.login_role_tag" type="text" class="brutal-input" placeholder="ROLE: ADMIN" />
            </div>
            <div>
              <label class="brutal-label" for="login-lvl">&gt; 等级标签</label>
              <input id="login-lvl" v-model="siteForm.login_level_tag" type="text" class="brutal-input" placeholder="LEVEL: 99" />
            </div>
          </div>

          <div class="section-divider mono">PUBLIC_SHARE // 公开分享页</div>

          <div>
            <label class="brutal-label" for="share-foot">&gt; 分享页底部署名</label>
            <input id="share-foot" v-model="siteForm.share_footer" type="text" class="brutal-input" placeholder="Powered by WOOPEN_OS" />
          </div>

          <div class="action-row">
            <button type="button" class="brutal-btn lime" :disabled="savingSite" @click="saveSiteSettings">
              {{ savingSite ? '保存中...' : '保存站点外观设置' }}
            </button>
          </div>
        </div>
      </div>

      <!-- Sticky Live Mini Brand Preview (#018 Holo Tilt) -->
      <div class="preview-sticky stagger-item" style="--stagger-i: 1;">
        <div v-holo-tilt class="brutal-card mini-preview-window">
          <div class="window-header">
            <div class="window-header-left">
              <span class="window-dot-led"></span>
              <span class="mini-win-title">{{ siteForm.login_title || 'WoOpen_Auth_v2.exe' }}</span>
            </div>
            <span class="brutal-badge dark">LIVE</span>
          </div>

          <div class="mini-id-card">
            <div class="mini-avatar">
              <img
                v-if="previewAvatarIsUrl"
                :src="siteForm.login_avatar"
                alt="Avatar Preview"
                referrerpolicy="no-referrer"
              />
              <span v-else>{{ siteForm.login_avatar || 'W' }}</span>
            </div>
            <div class="mini-tags">
              <span class="brutal-badge cyan">{{ siteForm.login_role_tag || 'ROLE: ADMIN' }}</span>
              <span class="brutal-badge magenta">{{ siteForm.login_level_tag || 'LEVEL: 99' }}</span>
            </div>
            <div class="mini-sys-name">{{ (siteForm.login_system_name || 'WOOPEN CLOUD SYSTEM').split(' ').join('\n') }}</div>
            <div class="mini-user mono">OPERATOR: {{ siteForm.login_username || 'Administrator' }}</div>
          </div>

          <div class="mini-share-foot mono">
            SHARE FOOTER // {{ siteForm.share_footer || 'Powered by WOOPEN_OS' }}
          </div>
        </div>
      </div>
    </section>

    <!-- Reusable Neo-Brutalist Confirmation Modal (Replaces ElMessageBox.confirm) -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="confirmState.visible" class="brutal-modal-backdrop" @click.self="closeConfirm">
          <div class="brutal-modal-panel" style="width: min(440px, 100%);" role="dialog" aria-modal="true" :aria-label="confirmState.title">
            <div class="window-header danger">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>{{ confirmState.title }}</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="closeConfirm">X</button>
            </div>
            <div class="hazard-stripe red"></div>
            <div class="brutal-modal-body">
              <p class="confirm-msg">{{ confirmState.message }}</p>
            </div>
            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" @click="closeConfirm">取消</button>
              <button type="button" class="brutal-btn danger" @click="executeConfirm">
                {{ confirmState.confirmLabel }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import BrutalSegmented from '../../components/BrutalSegmented.vue'
import { publicApi, settingsApi, monitorApi } from '../../api'
import { useUIStore } from '../../stores/ui'
import { isSafeExternalUrl } from '../../utils/escape'
import { useZeroShiftCopy, vHoloTilt } from '../../utils/motion'

const uiStore = useUIStore()
const { copiedKey, triggerCopy } = useZeroShiftCopy()

const activeTab = ref('cloud')
const tabOptions = [
  { value: 'cloud', label: '01 云盘与安全' },
  { value: 'webdav', label: '02 WebDAV 与直连' },
  { value: 'monitor', label: '03 监控与通知' },
  { value: 'brand', label: '04 品牌外观' }
]

const notifyChannels = [
  { value: 'bark', label: 'Bark (iOS)' },
  { value: 'serverchan', label: 'Server 酱' },
  { value: 'telegram', label: 'Telegram' },
  { value: 'pushplus', label: 'PushPlus' },
  { value: 'dingtalk', label: '钉钉机器人' },
  { value: 'wecom', label: '企微群' },
  { value: 'wecom_app', label: '企微应用' },
  { value: 'feishu', label: '飞书' },
  { value: 'webhook', label: 'Webhook' },
  { value: 'pushdeer', label: 'PushDeer' }
]

const CHANNEL_CLEAR_FIELDS: Record<string, string[]> = {
  bark: ['bark_url'],
  serverchan: ['serverchan_key'],
  telegram: ['telegram_bot_token', 'telegram_chat_id'],
  pushplus: ['pushplus_token'],
  dingtalk: ['dingtalk_webhook'],
  wecom: ['wecom_webhook'],
  wecom_app: ['wecom_app_config'],
  feishu: ['feishu_webhook'],
  webhook: ['webhook_url'],
  pushdeer: ['pushdeer_key']
}

const reveal = ref({
  refresh: false,
  access: false
})

const settings = ref({
  initialized: false,
  refresh_token: '',
  access_token: '',
  root_folder_id: '',
  site_title: '',
  site_logo: ''
})

const cloudForm = ref({
  refresh_token: '',
  access_token: '',
  root_folder_id: ''
})

const siteForm = ref({
  site_title: '',
  site_logo: '',
  login_username: '',
  login_title: '',
  login_avatar: '',
  login_role_tag: '',
  login_level_tag: '',
  login_system_name: '',
  share_footer: ''
})

const passwordForm = ref({
  old_password: '',
  new_password: '',
  confirm_password: ''
})

const pwdLengthOk = computed(() => passwordForm.value.new_password.length >= 12)

const directForm = ref({
  direct_referer_whitelist: '',
  direct_allow_empty_referer: true,
  direct_rate_limit: 60,
  direct_reject_placeholder: true
})

const webdavForm = ref({
  webdav_enabled: true,
  webdav_username: 'admin',
  webdav_password: '',
  webdav_readonly: false
})
const webdavPasswordSet = ref(false)
const webdavUrl = ref(`${window.location.origin}/dav/`)
const mountOS = ref('mac')

const winMountCmd = computed(
  () => `net use Z: ${webdavUrl.value} /user:${webdavForm.value.webdav_username || 'admin'} 你的密码`
)
const linuxMountCmd = computed(() => `sudo mount -t davfs ${webdavUrl.value} /mnt/webdav`)

const previewAvatarIsUrl = computed(() => {
  const val = siteForm.value.login_avatar
  return Boolean(val && isSafeExternalUrl(val))
})

// Monitor & Notify
const monitorForm = ref({
  monitor_enabled: false,
  monitor_interval: 300,
  notify_enabled: false,
  default_notify_channel: 'bark',
  bark_url: '',
  serverchan_key: '',
  telegram_bot_token: '',
  telegram_chat_id: '',
  pushplus_token: '',
  dingtalk_webhook: '',
  wecom_webhook: '',
  wecom_app_config: '',
  feishu_webhook: '',
  webhook_url: '',
  pushdeer_key: ''
})

const monitorStatus = ref({
  running: false,
  status: null as any
})

const intervalValue = ref(5)
const intervalUnit = ref(60)

function secondsToInterval(seconds: number) {
  for (const unit of [86400, 3600, 60]) {
    if (seconds >= unit && seconds % unit === 0) {
      intervalValue.value = seconds / unit
      intervalUnit.value = unit
      return
    }
  }
  intervalValue.value = Math.max(1, Math.round(seconds / 60))
  intervalUnit.value = 60
}

const notifications = ref<any[]>([])
const notificationPage = ref(1)
const notificationTotal = ref(0)
const loadingNotifications = ref(false)
const testingNotify = ref(false)
const savingMonitor = ref(false)
const checking = ref(false)
const clearingNotifications = ref(false)

const savingCloud = ref(false)
const savingSite = ref(false)
const savingDirect = ref(false)
const savingWebdav = ref(false)
const testing = ref(false)
const updatingPwd = ref(false)

let cloudReloadTimer: ReturnType<typeof setTimeout> | null = null

function clearReloadTimer() {
  if (cloudReloadTimer !== null) {
    clearTimeout(cloudReloadTimer)
    cloudReloadTimer = null
  }
}

// Local Neo-Brutalist Confirm Modal
const confirmState = ref({
  visible: false,
  title: '确认操作',
  message: '',
  confirmLabel: '确认',
  action: null as null | (() => Promise<void>)
})

function openConfirm(title: string, message: string, confirmLabel: string, action: () => Promise<void>) {
  confirmState.value = { visible: true, title, message, confirmLabel, action }
}

function closeConfirm() {
  confirmState.value.visible = false
  confirmState.value.action = null
}

async function executeConfirm() {
  const fn = confirmState.value.action
  closeConfirm()
  if (fn) await fn()
}

async function copySnippet(key: string, text: string, label: string) {
  await triggerCopy(
    key,
    text,
    () => uiStore.showToast('success', '已复制', `${label}已复制到剪贴板`),
    () => uiStore.showToast('error', '复制失败', '当前环境不支持自动复制')
  )
}

async function loadWebdavUrl() {
  try {
    const res = await publicApi.getSiteConfig()
    const url = res?.data?.webdav_url
    if (typeof url === 'string' && isSafeExternalUrl(url)) {
      webdavUrl.value = url
    }
  } catch {
    // keep fallback
  }
}

async function loadSettings() {
  try {
    const res = await settingsApi.get()
    settings.value = res.data
    cloudForm.value = {
      refresh_token: res.data.refresh_token || '',
      access_token: res.data.access_token || '',
      root_folder_id: res.data.root_folder_id || ''
    }
    siteForm.value = {
      site_title: res.data.site_title || '',
      site_logo: res.data.site_logo || '',
      login_username: res.data.login_username || '',
      login_title: res.data.login_title || '',
      login_avatar: res.data.login_avatar || '',
      login_role_tag: res.data.login_role_tag || '',
      login_level_tag: res.data.login_level_tag || '',
      login_system_name: res.data.login_system_name || '',
      share_footer: res.data.share_footer || ''
    }
    directForm.value = {
      direct_referer_whitelist: res.data.direct_referer_whitelist || '',
      direct_allow_empty_referer: res.data.direct_allow_empty_referer ?? true,
      direct_rate_limit: res.data.direct_rate_limit ?? 60,
      direct_reject_placeholder: res.data.direct_reject_placeholder ?? true
    }
    webdavForm.value = {
      webdav_enabled: res.data.webdav_enabled ?? true,
      webdav_username: res.data.webdav_username || 'admin',
      webdav_password: '',
      webdav_readonly: res.data.webdav_readonly ?? false
    }
    webdavPasswordSet.value = Boolean(res.data.webdav_password_set)
  } catch {
    // handled
  }
}

async function testToken() {
  const refreshToken = cloudForm.value.refresh_token
  const accessToken = cloudForm.value.access_token
  const payload = {
    refresh_token: refreshToken && !refreshToken.includes('****') ? refreshToken : '',
    access_token: accessToken && !accessToken.includes('****') ? accessToken : ''
  }
  if (!payload.refresh_token && !payload.access_token) {
    uiStore.showToast('warning', '缺少明文 Token', '请输入完整的 Refresh Token 或 Access Token 进行测试')
    return
  }
  testing.value = true
  try {
    await settingsApi.testToken(payload)
    uiStore.showToast('success', '连接成功', '联通云盘 Token 有效！')
  } catch {
    // handled
  } finally {
    testing.value = false
  }
}

async function saveCloudSettings() {
  const payload: Record<string, any> = {}
  const refreshToken = (cloudForm.value.refresh_token || '').trim()
  const accessToken = (cloudForm.value.access_token || '').trim()

  if (refreshToken && !refreshToken.includes('****')) {
    payload.refresh_token = refreshToken
  }
  if (accessToken && !accessToken.includes('****')) {
    payload.access_token = accessToken
  }
  if (cloudForm.value.root_folder_id !== undefined) {
    payload.root_folder_id = cloudForm.value.root_folder_id
  }

  savingCloud.value = true
  try {
    await settingsApi.update(payload)
    uiStore.showToast('success', '配置已保存', '正在重新连接联通云盘节点...')
    clearReloadTimer()
    cloudReloadTimer = setTimeout(() => {
      cloudReloadTimer = null
      loadSettings()
    }, 2000)
  } catch {
    // handled
  } finally {
    savingCloud.value = false
  }
}

function requestClearCloudToken(target: 'refresh_token' | 'access_token') {
  const label = target === 'refresh_token' ? 'Refresh Token' : 'Access Token'
  openConfirm(
    '清空云盘令牌 // CLEAR_TOKEN',
    `确定清空已保存的 ${label} 吗？清空后云盘连接可能会断开。`,
    '确定清空',
    async () => {
      savingCloud.value = true
      try {
        const payload =
          target === 'refresh_token' ? { clear_refresh_token: true } : { clear_access_token: true }
        await settingsApi.update(payload)
        if (target === 'refresh_token') cloudForm.value.refresh_token = ''
        else cloudForm.value.access_token = ''
        uiStore.showToast('success', '已清空', `${label} 已清除`)
        await loadSettings()
      } catch {
        // handled
      } finally {
        savingCloud.value = false
      }
    }
  )
}

async function saveSiteSettings() {
  savingSite.value = true
  try {
    await settingsApi.update(siteForm.value)
    uiStore.showToast('success', '站点外观已保存', '新品牌配置已立即生效')
  } catch {
    // handled
  } finally {
    savingSite.value = false
  }
}

async function saveDirectSettings() {
  savingDirect.value = true
  try {
    await settingsApi.update(directForm.value)
    uiStore.showToast('success', '直连设置已保存', '防盗链与限流规则已更新')
  } catch {
    // handled
  } finally {
    savingDirect.value = false
  }
}

async function saveWebdavSettings() {
  savingWebdav.value = true
  try {
    const payload: Record<string, any> = {
      webdav_enabled: webdavForm.value.webdav_enabled,
      webdav_username: webdavForm.value.webdav_username || 'admin',
      webdav_readonly: webdavForm.value.webdav_readonly
    }
    if (webdavForm.value.webdav_password && !webdavForm.value.webdav_password.includes('****')) {
      payload.webdav_password = webdavForm.value.webdav_password
    }
    await settingsApi.update(payload)
    uiStore.showToast('success', 'WebDAV 设置已保存', '挂载配置已同步生效')
    webdavForm.value.webdav_password = ''
    loadSettings()
  } catch {
    // handled
  } finally {
    savingWebdav.value = false
  }
}

function requestClearWebdavPassword() {
  openConfirm(
    '清空独立密码 // WEBDAV',
    '确定清空独立的 WebDAV 密码吗？清空后将自动沿用后台管理员密码。',
    '确定清空',
    async () => {
      savingWebdav.value = true
      try {
        await settingsApi.update({ clear_webdav_password: true })
        webdavForm.value.webdav_password = ''
        webdavPasswordSet.value = false
        uiStore.showToast('success', '已清空', 'WebDAV 独立密码已清除')
        await loadSettings()
      } catch {
        // handled
      } finally {
        savingWebdav.value = false
      }
    }
  )
}

async function updatePassword() {
  if (!passwordForm.value.old_password || !passwordForm.value.new_password) {
    uiStore.showToast('warning', '信息不完整', '请填写原密码与新密码')
    return
  }
  if (passwordForm.value.new_password.length < 12) {
    uiStore.showToast('warning', '密码过短', '新密码长度不能少于 12 位')
    return
  }
  if (passwordForm.value.new_password !== passwordForm.value.confirm_password) {
    uiStore.showToast('error', '密码不一致', '两次输入的新密码不匹配')
    return
  }
  updatingPwd.value = true
  try {
    await settingsApi.updatePassword(passwordForm.value.old_password, passwordForm.value.new_password)
    uiStore.showToast('success', '密码已更新', '管理员登录密码修改成功')
    passwordForm.value = { old_password: '', new_password: '', confirm_password: '' }
  } catch {
    // handled
  } finally {
    updatingPwd.value = false
  }
}

async function loadMonitorSettings() {
  try {
    const res = await monitorApi.getSettings()
    monitorForm.value = {
      monitor_enabled: Boolean(res.data.monitor_enabled),
      monitor_interval: res.data.monitor_interval || 300,
      notify_enabled: Boolean(res.data.notify_enabled),
      default_notify_channel: res.data.default_notify_channel || 'bark',
      bark_url: res.data.bark_url || '',
      serverchan_key: res.data.serverchan_key || '',
      telegram_bot_token: res.data.telegram_bot_token || '',
      telegram_chat_id: res.data.telegram_chat_id || '',
      pushplus_token: res.data.pushplus_token || '',
      dingtalk_webhook: res.data.dingtalk_webhook || '',
      wecom_webhook: res.data.wecom_webhook || '',
      wecom_app_config: res.data.wecom_app_config || '',
      feishu_webhook: res.data.feishu_webhook || '',
      webhook_url: res.data.webhook_url || '',
      pushdeer_key: res.data.pushdeer_key || ''
    }
    secondsToInterval(monitorForm.value.monitor_interval)
  } catch {
    // handled
  }
}

async function loadMonitorStatus() {
  try {
    const res = await monitorApi.getStatus()
    monitorStatus.value = {
      running: Boolean(res.data.running),
      status: res.data.status
    }
  } catch {
    // handled
  }
}

async function loadNotifications() {
  loadingNotifications.value = true
  try {
    const res = await monitorApi.getNotifications(notificationPage.value, 10)
    notifications.value = res.data.logs || []
    notificationTotal.value = res.data.total || 0
  } catch {
    // handled
  } finally {
    loadingNotifications.value = false
  }
}

function changeNotificationPage(next: number) {
  notificationPage.value = next
  loadNotifications()
}

async function saveMonitorSettings() {
  savingMonitor.value = true
  try {
    const filterMasked = (v: string) => (v.includes('****') ? '' : v)
    await monitorApi.updateSettings({
      monitor_enabled: monitorForm.value.monitor_enabled,
      monitor_interval: intervalValue.value * intervalUnit.value,
      notify_enabled: monitorForm.value.notify_enabled,
      default_notify_channel: monitorForm.value.default_notify_channel,
      bark_url: filterMasked(monitorForm.value.bark_url),
      serverchan_key: filterMasked(monitorForm.value.serverchan_key),
      telegram_bot_token: filterMasked(monitorForm.value.telegram_bot_token),
      telegram_chat_id: filterMasked(monitorForm.value.telegram_chat_id),
      pushplus_token: filterMasked(monitorForm.value.pushplus_token),
      dingtalk_webhook: filterMasked(monitorForm.value.dingtalk_webhook),
      wecom_webhook: filterMasked(monitorForm.value.wecom_webhook),
      wecom_app_config: filterMasked(monitorForm.value.wecom_app_config),
      feishu_webhook: filterMasked(monitorForm.value.feishu_webhook),
      webhook_url: filterMasked(monitorForm.value.webhook_url),
      pushdeer_key: filterMasked(monitorForm.value.pushdeer_key)
    })
    uiStore.showToast('success', '监控配置已保存', '巡检策略与通知渠道已更新')
    loadMonitorStatus()
  } catch {
    // handled
  } finally {
    savingMonitor.value = false
  }
}

function requestClearNotifyChannel() {
  const channel = monitorForm.value.default_notify_channel
  const fields = CHANNEL_CLEAR_FIELDS[channel]
  if (!fields || fields.length === 0) return
  const label = getChannelLabel(channel)

  openConfirm(
    '清空渠道凭据 // NOTIFY',
    `确定清空当前通知渠道（${label}）的凭据配置吗？`,
    '确定清空',
    async () => {
      savingMonitor.value = true
      try {
        await monitorApi.updateSettings({
          monitor_enabled: monitorForm.value.monitor_enabled,
          monitor_interval: intervalValue.value * intervalUnit.value,
          notify_enabled: monitorForm.value.notify_enabled,
          default_notify_channel: monitorForm.value.default_notify_channel,
          clear_channels: fields
        })
        for (const key of fields) {
          ;(monitorForm.value as Record<string, any>)[key] = ''
        }
        uiStore.showToast('success', '已清空渠道', `${label} 凭据已移除`)
        await loadMonitorSettings()
        loadMonitorStatus()
      } catch {
        // handled
      } finally {
        savingMonitor.value = false
      }
    }
  )
}

async function testNotify() {
  testingNotify.value = true
  try {
    const res = await monitorApi.testNotify()
    const results = (res.data || {}) as Record<string, string>
    const summary = Object.entries(results)
      .map(([k, v]) => `${getChannelLabel(k)}: ${v}`)
      .join(' | ')
    uiStore.showToast('success', '测试推送完成', summary || '通知已发送', { duration: 4800 })
    loadNotifications()
  } catch {
    // handled
  } finally {
    testingNotify.value = false
  }
}

async function checkNow() {
  checking.value = true
  try {
    await monitorApi.checkNow()
    uiStore.showToast('success', '巡检完成', '已刷新最新云盘 Token 健康状态')
    loadMonitorStatus()
    loadNotifications()
  } catch {
    // handled
  } finally {
    checking.value = false
  }
}

function requestClearNotifications() {
  openConfirm('清空通知日志 // PURGE', '确定永久清空所有告警通知历史记录吗？', '确定清空', async () => {
    clearingNotifications.value = true
    try {
      await monitorApi.clearNotifications()
      notificationPage.value = 1
      uiStore.showToast('success', '已清空', '通知审计日志已清除')
      loadNotifications()
    } catch {
      // handled
    } finally {
      clearingNotifications.value = false
    }
  })
}

function getChannelLabel(channel: string): string {
  const map: Record<string, string> = {
    bark: 'Bark',
    serverchan: 'Server酱',
    telegram: 'Telegram',
    pushplus: 'PushPlus',
    dingtalk: '钉钉',
    wecom: '企微群',
    wecom_app: '企微应用',
    feishu: '飞书',
    webhook: 'Webhook',
    pushdeer: 'PushDeer',
    token_expired: '令牌失效',
    token_recovered: '令牌恢复',
    test: '测试通知'
  }
  return map[channel] || channel || '-'
}

function formatTime(timeStr: string): string {
  if (!timeStr) return '-'
  const d = new Date(timeStr)
  return Number.isNaN(d.getTime()) ? timeStr : d.toLocaleString('zh-CN')
}

onMounted(() => {
  loadSettings()
  loadWebdavUrl()
  loadMonitorSettings()
  loadMonitorStatus()
  loadNotifications()
})

onUnmounted(() => {
  clearReloadTimer()
})
</script>

<style scoped>
.settings-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.settings-nav-bar {
  display: flex;
  width: 100%;
}

.domain-grid {
  display: grid;
  gap: 18px;
  align-items: start;
}

.domain-grid.two-col {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.domain-grid.brand-split {
  grid-template-columns: 1.35fr 0.9fr;
}

.monitor-stack {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.form-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.two-col-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.secret-input-row {
  display: flex;
  align-items: stretch;
}

.secret-input-row .brutal-input {
  flex: 1;
  border-right: none;
}

.eye-toggle {
  border: var(--border-2);
  background: var(--surface-muted);
  color: var(--ink-primary);
  font-family: var(--font-mono);
  font-size: 11px;
  font-weight: 800;
  padding: 0 12px;
  cursor: pointer;
  white-space: nowrap;
}

.eye-toggle:hover {
  background: var(--acid-cyan);
}

.toggle-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
}

.action-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

/* WebDAV Mount Box */
.mount-guide-box {
  border-top: 2px dashed var(--ink-primary);
  padding-top: 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.mount-url-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 10px;
  background: var(--surface-terminal);
  color: var(--acid-lime);
  border: 2px solid var(--ink-primary);
}

.mount-url-val {
  font-size: 12px;
  font-weight: 800;
  word-break: break-all;
}

.os-cmd-box {
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
  padding: 10px 12px;
  font-size: 12px;
  line-height: 1.55;
}

.cmd-line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.cmd-line code {
  word-break: break-all;
  font-weight: 800;
}

/* Monitor & 10 Channels */
.interval-row {
  display: flex;
  gap: 8px;
}

.monitor-terminal {
  background: var(--surface-terminal);
  color: var(--pure-white);
  border: 2px solid var(--ink-primary);
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 12px;
}

.term-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.term-err {
  color: #ff7b7b;
  font-size: 11px;
  word-break: break-word;
  border-top: 1px dashed #3a3a40;
  padding-top: 6px;
}

.channel-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(100px, 1fr));
  gap: 6px;
}

.channel-chip {
  background: var(--surface-window);
  border: 2px solid var(--ink-primary);
  padding: 7px 6px;
  font-size: 11px;
  font-weight: 800;
  cursor: pointer;
  text-align: center;
  transition: background-color var(--dur-hover) var(--ease-out);
}

.channel-chip:hover {
  background: var(--acid-cyan);
}

.channel-chip.active {
  background: var(--acid-lime);
  box-shadow: 2px 2px 0 var(--ink-primary);
}

.channel-config-box {
  padding: 12px;
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
}

.log-table-wrap {
  overflow-x: auto;
}

.err-col {
  color: #b50000;
  font-size: 11px;
}

.log-pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  border-top: 2px solid var(--ink-primary);
  background: var(--surface-subtle);
  font-size: 12px;
}

/* Brand & Live Mini Preview */
.section-divider {
  font-size: 11px;
  font-weight: 900;
  color: var(--ink-muted);
  border-bottom: 2px solid var(--ink-primary);
  padding-bottom: 4px;
  margin-top: 4px;
}

.preview-sticky {
  position: sticky;
  top: 0;
}

.mini-preview-window {
  overflow: hidden;
}

.mini-win-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
}

.mini-id-card {
  background: var(--acid-lime);
  padding: 22px 18px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  border-bottom: var(--border-3);
}

.mini-avatar {
  width: 68px;
  height: 68px;
  background: var(--pure-white);
  border: 3px solid var(--ink-primary);
  box-shadow: 4px 4px 0 var(--ink-primary);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 30px;
  font-weight: 900;
  overflow: hidden;
}

.mini-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.mini-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.mini-sys-name {
  font-size: 26px;
  font-weight: 900;
  line-height: 0.96;
  white-space: pre-line;
  word-break: break-word;
}

.mini-user {
  font-size: 11px;
  font-weight: 800;
  background: var(--surface-terminal);
  color: var(--acid-lime);
  padding: 5px 8px;
  display: inline-block;
  align-self: flex-start;
}

.mini-share-foot {
  padding: 10px 14px;
  background: var(--surface-subtle);
  font-size: 11px;
  font-weight: 800;
  color: var(--ink-secondary);
  text-align: center;
  word-break: break-word;
}

.confirm-msg {
  margin: 0;
  font-size: 14px;
  line-height: 1.6;
}

@media (max-width: 1024px) {
  .domain-grid.two-col,
  .domain-grid.brand-split {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 768px) {
  .two-col-fields {
    grid-template-columns: 1fr;
  }
}
</style>
