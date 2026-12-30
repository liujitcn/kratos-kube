import { useEffect, useRef, useState } from 'react'

/** 仅当前页面显示短提示，离开后停止计时。 */
export function usePageToast() {
  const [toast, setToast] = useState('')
  const timer = useRef<ReturnType<typeof setTimeout>>()
  useEffect(() => () => clearTimeout(timer.current), [])
  function showToast(label: string) {
    clearTimeout(timer.current)
    setToast(label)
    timer.current = setTimeout(() => setToast(''), 1250)
  }
  return { toast, showToast }
}
