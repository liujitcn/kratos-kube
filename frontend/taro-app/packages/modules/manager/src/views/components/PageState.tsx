import { Image, Text, View } from '@tarojs/components'
import { KratosEmpty, useI18n, useThemeStore } from '@liujitcn/kratos-taro-app-core'
import { monitorIcons } from '../icons'

/** 监控和消息页共用首屏骨架及重试入口。 */
export default function PageState({ failed, retry }: { failed: boolean; retry: () => void }) {
  const { t } = useI18n()
  const dark = useThemeStore((state) => state.theme === 'dark')
  if (failed)
    return (
      <View className='m-card m-empty'>
        <Image className='m-icon' src={monitorIcons(dark).failure} />
        <KratosEmpty title={t('kube.failed')} />
        <View className='m-retry' onClick={retry}>
          {t('kube.retry')}
        </View>
      </View>
    )
  return (
    <>
      <Text className='m-loading m-muted'>{t('kube.loading')}</Text>
      {[0, 1, 2].map((i) => (
        <View key={i} className='m-card m-skeleton'>
          <View className='m-bone' style={{ width: '44%' }} />
          <View className='m-bone' />
          <View className='m-bone' style={{ width: '68%' }} />
        </View>
      ))}
    </>
  )
}
