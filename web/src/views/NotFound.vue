<template>
  <div class="notfound-wrapper">
    <div class="window-frame notfound-window">
      <div class="window-header danger">
        <div class="window-header-left">
          <span class="window-dot-led"></span>
          <span>系统错误 // ERROR_HANDLER_V2</span>
        </div>
        <button type="button" class="win-ctrl-btn close" aria-label="返回首页" @click="router.push('/')">
          X
        </button>
      </div>
      <div class="hazard-stripe red"></div>

      <div class="content-area">
        <div class="error-code mono">404</div>
        <h1 class="error-title">// 页面未找到 NOT_FOUND</h1>

        <div class="terminal-diag mono">
          <div>&gt; ROUTE: {{ route.fullPath }}</div>
          <div>&gt; ERROR_CODE: HTTP_404_NOT_FOUND</div>
          <div>&gt; STATUS: 请求的资源不存在或已被移除</div>
        </div>

        <div class="action-row">
          <button type="button" class="brutal-btn lg lime" @click="router.push('/')">
            返回首页
          </button>
          <button type="button" class="brutal-btn lg ghost" @click="router.back()">
            返回上一页
          </button>
        </div>
      </div>

      <div class="window-footer mono">
        WOOPEN_OS // BRUTAL_ERROR_HANDLER_v2
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useRoute, useRouter } from 'vue-router'

const route = useRoute()
const router = useRouter()
</script>

<style scoped>
.notfound-wrapper {
  width: 100%;
  min-height: 100vh;
  display: flex;
  justify-content: center;
  align-items: center;
  padding: 20px;
}

.notfound-window {
  width: min(480px, 100%);
}

.content-area {
  padding: 30px 26px;
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 14px;
}

.error-code {
  font-size: 86px;
  font-weight: 900;
  color: var(--signal-red);
  line-height: 0.95;
  text-shadow: 6px 6px 0 var(--ink-primary);
  letter-spacing: -0.04em;
  transition: text-shadow var(--dur-hover) var(--ease-out);
}

.error-code:hover {
  text-shadow: -4px 4px 0 var(--acid-cyan), 5px -3px 0 var(--acid-lime);
}

.error-title {
  margin: 0;
  font-size: 20px;
  font-weight: 900;
  letter-spacing: 0.02em;
}

.terminal-diag {
  width: 100%;
  background: var(--surface-terminal);
  color: var(--acid-lime);
  border: var(--border-2);
  box-shadow: 4px 4px 0 var(--ink-primary);
  padding: 14px;
  font-size: 12px;
  line-height: 1.7;
  text-align: left;
  word-break: break-all;
}

.action-row {
  display: flex;
  gap: 10px;
  width: 100%;
  margin-top: 4px;
}

.action-row .brutal-btn {
  flex: 1;
}

.window-footer {
  padding: 10px 16px;
  background: var(--surface-subtle);
  border-top: var(--border-3);
  text-align: center;
  font-size: 11px;
  font-weight: 800;
  color: var(--ink-secondary);
}

@media (max-width: 500px) {
  .error-code {
    font-size: 68px;
  }

  .action-row {
    flex-direction: column;
  }
}
</style>
