import { ref } from 'vue'

const lastResponse = ref<unknown>(null)

export function useDebugPanel() {
  function setDebugData(data: unknown) {
    lastResponse.value = data
  }

  return { lastResponse, setDebugData }
}
