import { onUnmounted, ref } from 'vue'

/** 仅当前页面显示短提示，离开后停止计时。 */
export function usePageToast() {
  const toast = ref('')
  let timer: ReturnType<typeof setTimeout>
  onUnmounted(() => clearTimeout(timer))
  function showToast(label: string) {
    clearTimeout(timer)
    toast.value = label
    timer = setTimeout(() => {
      toast.value = ''
    }, 1250)
  }
  return { toast, showToast }
}
