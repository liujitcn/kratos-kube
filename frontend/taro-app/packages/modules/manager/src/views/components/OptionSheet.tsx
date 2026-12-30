import { Image, ScrollView, Text, View } from '@tarojs/components'
import { useThemeStore } from '@liujitcn/kratos-taro-app-core'
import { monitorIcons } from '../icons'
import type { Selector } from '../presentation'

/** 监控筛选、消息分类和操作确认共用的底部面板。 */
export default function OptionSheet({ sheet, close }: { sheet: Selector; close: () => void }) {
  const icons = monitorIcons(useThemeStore((state) => state.theme === 'dark'))
  return (
    <View className='m-mask' onClick={close}>
      <View className='m-sheet' onClick={(e) => e.stopPropagation()}>
        <View className='m-between m-sheet-head'>
          <Text className='m-title'>{sheet.title}</Text>
          <View className='m-row m-close' onClick={close}>
            <Image className='m-icon' src={icons.x} />
          </View>
        </View>
        <ScrollView scrollY className='m-sheet-list' style={{ height: sheet.labels.length * 48 + 'px' }}>
          {sheet.labels.map((label, i) => (
            <View
              key={i}
              className={`m-between m-option ${sheet.danger === i ? 'm-danger' : ''} ${sheet.index === i ? 'm-accent m-bold' : ''}`}
              onClick={() => {
                close()
                sheet.select(i)
              }}
            >
              {label}
              {sheet.index === i && <Image className='m-icon' src={icons.check} />}
            </View>
          ))}
        </ScrollView>
      </View>
    </View>
  )
}
