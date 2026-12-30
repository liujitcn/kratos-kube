const icons: Record<string, string> = {
  clusters:
    'M12 2 18 5v6l-6 3-6-3V5z M6 5l6 3 6-3m-6 3v6M6 9l-4 2v7l6 3 4-2v-5m-10-3 6 3v7m10-12 4 2v7l-6 3-4-2m10-8-6 3v7',
  go: 'm9 5 7 7-7 7',
  down: 'm6 9 6 6 6-6',
  x: 'm6 6 12 12M6 18 18 6',
  check: 'm4 12 5 5L20 6',
  refresh: 'M20 10A8 8 0 0 0 6 6L3 9m0-5v5h5m-4 5a8 8 0 0 0 14 4l3-3m0 5v-5h-5',
  search: 'M17 10.5a6.5 6.5 0 1 1-13 0 6.5 6.5 0 0 1 13 0ZM15.5 15.5 21 21',
  monitoring: 'M3 4h18v14H3zM9 21h6M12 18v3M3 12h4l2.5-4 4 7 3-5 1.5 2h3',
  issues: 'M12 3 22 20H2zM12 9v5m0 2.6v.2',
  nodes: 'M3 3.5h18v7H3zm0 10h18v7H3zM6 7h.5m-.5 10h.5m9-10h2m-2 10h2',
  workloads: 'm12 2 9 5v10l-9 5-9-5V7zM3 7l9 5 9-5m-9 5v10M7.5 4.5l9 5V14',
  namespaces: 'M2.5 5h7l2 2H22l-2 12H3zM5 10h14',
  resources: 'M3 3h7v7H3zm11 0h7v7h-7zM3 14h7v7H3zm11 0h7v7h-7z',
  capacity: 'M3 4v16h18m-14-4v-4m5 4V6m5 10V9',
  topology: 'M9 3h6v5H9zM3 16h6v5H3zm12 0h6v5h-6zM12 8v4m-6 4v-4h12v4',
  events: 'M5 4h14v17H5zM9 3h6v3H9zm0 7h6m-6 4h6m-6 3h3',
  timeline: 'M3 11a9 9 0 1 1 2 7M3 5v6h6M12 7v5l3 2',
  alerts: 'M4 17h16l-2-4V9a6 6 0 1 0-12 0v4zM10 20q2 2 4 0',
  release: 'm12 3 9 5-9 5-9-5zm-9 9 9 5 9-5m-18 4 9 5 9-5',
  helm: 'M12 2v20M2 12h20m-17-7 14 14m0-14L5 19M20 12a8 8 0 1 0-16 0 8 8 0 0 0 16 0Zm-5 0a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z',
  gitops: 'M5 4h5v5H5zM5 16h5v5H5zM15 4h5v5h-5zM7.5 9v7m10-7q0 5-10 5',
  empty: 'm3 12 4-7h10l4 7v7H3zm0 0h5l1 3h6l1-3h5',
  log: 'M3 4h18v16H3zm4 5 3 3-3 3m6 0h4',
  branch: 'M5 4v11h14m-5-5 5 5-5 5',
}
const fills: Record<string, string> = {
  monitoring: 'M3 4h18v14H3z',
  nodes: 'M3 3.5h18v7H3z',
  workloads: 'm12 2 9 5-9 5-9-5Z',
  resources: 'M3 3h7v7H3zm11 11h7v7h-7Z',
  issues: 'M12 3 22 20H2z',
  events: 'M9 3h6v3H9Z',
  capacity: 'M10 6h4v10h-4z',
  timeline: 'M12 4a8 8 0 0 1 8 8h-8Z',
  topology: 'M9 3h6v5H9Z',
  release: 'm12 3 9 5-9 5-9-5z',
}

/** 与底座导航图标使用相同的 SVG 图片格式。 */
function svgImage(svg: string) {
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
}

/** 生成线形图标，颜色随深浅主题变化。 */
export function monitorIcons(dark: boolean) {
  const ink = dark ? '#28f0d4' : '#007e71'
  const teal = dark ? '#28f0d4' : '#039e8c'
  const muted = dark ? '#9eb1c3' : '#5a7083'
  const dim = dark ? '#8ca2b8' : '#718498'
  const text = dark ? '#e9f4f6' : '#102232'
  const paths = {
    ...icons,
    forward: icons.go,
    expand: icons.down,
    scope: icons.clusters,
    next: icons.go,
    online: icons.monitoring,
    failure: icons.issues,
    arrow: icons.go,
  }
  const colors: Record<string, string> = {
    go: muted,
    down: muted,
    log: dim,
    next: dim,
    search: dim,
    empty: dim,
    failure: dim,
    arrow: text,
    x: text,
    clusters: teal,
    branch: teal,
  }
  const result: Record<string, string> = {}
  for (const [key, path] of Object.entries(paths)) {
    const stroke = colors[key] || ink
    const fill = fills[key]
      ? `<path d="${fills[key]}" fill="${dark ? '#28f0d4' : '#039e8c'}" fill-opacity=".17" stroke="${teal}" stroke-width="1.6"/>`
      : ''
    result[key] = svgImage(
      `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="${stroke}" stroke-width="${fills[key] ? 1.6 : 1.75}" stroke-linecap="round" stroke-linejoin="round">${fill}<path d="${path}"/></svg>`,
    )
  }
  return result
}

/** 按当前主题绘制原型中的集群插画。 */
export function clusterArt(dark: boolean) {
  function pile(x: number, y: number, h: number, col: string, front: string, top: string) {
    const layer = `<path d="M-21 0 0 11V21L-21 10Z" fill="${front}"/><path d="M21 0 0 11V21L21 10Z" fill="${col}"/><path d="M-21 0 0-11 21 0 0 11Z" fill="${top}" stroke="#ffffff" stroke-width=".65"/><path d="m-17 6 7 3.7" stroke="#ffffff" stroke-width="1.2"/><path d="m12 10 2-1m2-1 2-1" stroke="#b6f9ec" stroke-width="1.5"/>`
    return `<g transform="translate(${x} ${y})"><path d="m-24 11 24 13 24-13v3L0 27l-24-13z" fill="#068879" opacity=".12"/>${Array.from({ length: h }, (_, i) => `<g transform="translate(0 ${-i * 11})">${layer}</g>`).join('')}</g>`
  }
  return svgImage(`<svg xmlns="http://www.w3.org/2000/svg" width="180" height="94" viewBox="0 0 180 94">
 <g fill="none" stroke="${dark ? '#28f0d4' : '#039e8c'}" opacity=".17" stroke-width=".75">
 ${Array.from({ length: 9 }, (_, i) => `<path d="M${i * 25 - 110} 1l180 94M${i * 25 + 86} 1l-180 94"/>`).join('')}</g>
 <g stroke="#20beaa" stroke-width="1" stroke-linejoin="round" fill="none" opacity=".65">
 <path d="M4 39 25 50 44 40 72 55 105 38 144 59l38-20M23 76l33-18 42 22 43-23 33 17"/>
 <path d="M21 12l36 19 20-11M120 17l19-10 37 19M146 41l31-16" stroke-dasharray="3 3"/></g>
 <g fill="#18c8b4"><path d="m20 50 5-3 5 3-5 3zM134 7l5-3 5 3-5 3zM89 80l9-4 8 4-8 4zM157 68l5-3 5 3-5 3z"/></g>
 ${pile(103, 42, 3, '#028c81', '#22bdaf', '#72e0cf')}
 ${pile(58, 53, 2, '#3097b0', '#6cc4d4', '#c1eef1')}
 ${pile(140, 54, 2, '#009688', '#3fcdbc', '#9debdc')}
 <path d="m76 72 10-5 10 5-10 5z" fill="#98e6df"/><path d="m76 72 10 5v9l-10-5z" fill="#46c8bd"/><path d="m96 72-10 5v9l10-5z" fill="#149d98"/></svg>`)
}
