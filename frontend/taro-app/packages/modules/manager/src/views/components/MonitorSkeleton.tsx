import { View } from '@tarojs/components'
import { useI18n } from '@liujitcn/kratos-taro-app-core'
import type { MonitorSkeletonLayout } from '../presentation'

/** 按当前监控内容的布局占位，等待查询返回。 */
export default function MonitorSkeleton({ layout }: { layout: MonitorSkeletonLayout }) {
  const { t } = useI18n()
  return (
    <View
      className='m-state'
      role='status'
      ariaRole='status'
      ariaLabel={t('kube.loading')}
      aria-label={t('kube.loading')}
    >
      {layout === 'home' && (
        <View className='m-card m-cover' aria-hidden='true'>
          <View className='m-headline m-skeleton-copy'>
            <View className='m-bone m-bone-title' />
            <View className='m-bone m-bone-meta' />
          </View>
          <View className='m-stats'>
            {[1, 2, 3].map((i) => (
              <View key={i} className='m-stat m-skeleton-copy'>
                <View className='m-bone m-bone-number' />
                <View className='m-bone m-bone-label' />
              </View>
            ))}
          </View>
        </View>
      )}

      {layout === 'metrics' && (
        <View className='m-card m-pad m-skeleton-copy' aria-hidden='true'>
          <View className='m-between'>
            <View className='m-bone m-bone-title' />
            <View className='m-bone m-bone-badge' />
          </View>
          <View className='m-bone m-bone-chart' />
        </View>
      )}

      {(layout === 'cluster' || layout === 'metrics') &&
        (layout === 'cluster' ? [1, 2] : [1]).map((i) => (
          <View key={i} className='m-card m-cluster' aria-hidden='true'>
            <View className='m-row'>
              <View className='m-bone m-bone-icon' />
              <View className='m-grow m-skeleton-copy'>
                <View className='m-bone m-bone-title' />
                <View className='m-bone m-bone-meta' />
              </View>
              <View className='m-bone m-bone-badge' />
            </View>
            <View className='m-between m-counters'>
              {[1, 2, 3].map((stat) => (
                <View key={stat} className='m-bone m-bone-label' />
              ))}
            </View>
            <View className='m-skeleton-copy'>
              <View className='m-bone m-bone-track' />
              <View className='m-bone m-bone-track' />
            </View>
          </View>
        ))}

      {(layout === 'home' || layout === 'list') && (
        <View className='m-card' aria-hidden='true'>
          {(layout === 'home' ? [1, 2] : [1, 2, 3, 4, 5]).map((i) => (
            <View key={i} className='m-item m-row'>
              <View className='m-bone m-bone-icon' />
              <View className='m-grow m-skeleton-copy'>
                <View className='m-bone m-bone-title' />
                <View className='m-bone m-bone-meta' />
              </View>
              <View className='m-bone m-bone-badge' />
            </View>
          ))}
        </View>
      )}
    </View>
  )
}
