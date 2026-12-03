import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

export const useAuthStore = defineStore('auth', () => {
  const token = ref<string | null>(localStorage.getItem('woopen_token'))

  const isLoggedIn = computed(() => !!token.value)

  function setToken(newToken: string) {
    token.value = newToken
    localStorage.setItem('woopen_token', newToken)
  }

  function logout() {
    token.value = null
    localStorage.removeItem('woopen_token')
  }

  return {
    token,
    isLoggedIn,
    setToken,
    logout
  }
})
