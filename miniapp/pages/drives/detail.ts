import { getDriveDetail } from '../../utils/api'
import { km, duration, durationParts, speed as fmtSpeed, kwh, temp, pressure } from '../../utils/format'
import { wgs84ToGcj02 } from '../../utils/coord'
import { createElement, Chart, Line, Interval, Axis, Legend, Tooltip } from '@antv/f2'

/** Split "12.3 km" → { val: "12.3", unit: "km" } */
function splitUnit(s: string): { val: string; unit: string } {
  const m = s.match(/^(-?[\d.]+)\s*(.*)$/)
  if (!m) return { val: s, unit: '' }
  return { val: m[1], unit: m[2] }
}

interface DriveDisplay extends DriveInfo {
  displayDistance: string
  displayDistanceVal: string
  displayDistanceUnit: string
  displayDuration: string
  displayDurationPart1: string
  displayDurationUnit1: string
  displayDurationPart2: string
  displayDurationUnit2: string
  displayBatteryChange: string
  displayBatteryChangeVal: string
  displayBatteryChangeUnit: string
  displayEnergyUsed: string
  displayEnergyUsedVal: string
  displayEnergyUsedUnit: string
  displaySpeedMax: string
  displaySpeedMaxVal: string
  displaySpeedMaxUnit: string
  displaySpeedAvg: string
  displaySpeedAvgVal: string
  displaySpeedAvgUnit: string
  displayRangeChange: string
  displayRangeChangeVal: string
  displayRangeChangeUnit: string
  displayConsumption: string
  displayConsumptionVal: string
  displayConsumptionUnit: string
  displayOutsideTemp: string
  displayOutsideTempVal: string
  displayOutsideTempUnit: string
  displayInsideTemp: string
  displayInsideTempVal: string
  displayInsideTempUnit: string
  displayPowerMax: string
  displayPowerMaxVal: string
  displayPowerMaxUnit: string
  displayPowerMin: string
  displayPowerMinVal: string
  displayPowerMinUnit: string
  displayRangeAchievement: string
  displayRangeAchievementVal: string
  displayRangeAchievementUnit: string
  displayStartBattery: string
  displayStartBatteryVal: string
  displayStartBatteryUnit: string
  displayEndBattery: string
  displayEndBatteryVal: string
  displayEndBatteryUnit: string
  displayTpmsAvgFLVal: string
  displayTpmsAvgFLUnit: string
  displayTpmsAvgFRVal: string
  displayTpmsAvgFRUnit: string
  displayTpmsAvgRLVal: string
  displayTpmsAvgRLUnit: string
  displayTpmsAvgRRVal: string
  displayTpmsAvgRRUnit: string
  displayModuleTempMaxVal: string
  displayModuleTempMaxUnit: string
  displayModuleTempMinVal: string
  displayModuleTempMinUnit: string
  displayOutsideTempPosAvgVal: string
  displayOutsideTempPosAvgUnit: string
  displayStartTime: string
  displayEndTime: string
  displayStartDate: string
  displayEndDate: string
}

interface PolylinePoint {
  latitude: number
  longitude: number
}

interface MapPolyline {
  points: PolylinePoint[]
  color: string
  width: number
  arrowLine?: boolean
}

interface MapMarker {
  id: number
  latitude: number
  longitude: number
  iconPath: string
  width: number
  height: number
  anchor?: { x: number; y: number }
  callout?: {
    content: string
    display: string
    color?: string
    bgColor?: string
    borderRadius?: number
    borderWidth?: number
    borderColor?: string
    padding?: number
    fontSize?: number
  }
}

const SPEED_STOPS: { speed: number; r: number; g: number; b: number }[] = [
  { speed: 0,   r: 192, g: 57,  b: 43 },
  { speed: 20,  r: 230, g: 126, b: 34 },
  { speed: 40,  r: 241, g: 196, b: 15 },
  { speed: 60,  r: 39,  g: 174, b: 96 },
  { speed: 90, r: 22,  g: 120, b: 60 },
]

function speedToColor(speed: number | undefined | null): string {
  const v = Math.max(0, speed ?? 0)
  if (v >= SPEED_STOPS[SPEED_STOPS.length - 1].speed) {
    const c = SPEED_STOPS[SPEED_STOPS.length - 1]
    return rgbHex(c.r, c.g, c.b)
  }
  for (let i = 0; i < SPEED_STOPS.length - 1; i++) {
    const a = SPEED_STOPS[i], b = SPEED_STOPS[i + 1]
    if (v <= b.speed) {
      const t = (v - a.speed) / (b.speed - a.speed)
      return rgbHex(
        Math.round(a.r + (b.r - a.r) * t),
        Math.round(a.g + (b.g - a.g) * t),
        Math.round(a.b + (b.b - a.b) * t),
      )
    }
  }
  const c = SPEED_STOPS[SPEED_STOPS.length - 1]
  return rgbHex(c.r, c.g, c.b)
}

function rgbHex(r: number, g: number, b: number): string {
  return '#' + ((1 << 24) + (r << 16) + (g << 8) + b).toString(16).slice(1)
}

// --- Chart data (module-level for onRender closures) ---
let _speedPowerData: Array<{ idx: number; speed: number | null; power: number | null }> = []
let _tpmsData: Array<{ idx: number; value: number; type: string }> = []
let _batteryTempData: Array<{ idx: number; value: number; type: string }> = []
let _histogramData: Array<{ speed: string; elapsed: number }> = []
let _timeLabels: string[] = []

// --- Layout state ---
let _windowHeight = 0
let _panelPageTop = 0
let _tabTimer: ReturnType<typeof setTimeout> | null = null
let _mapTimer: ReturnType<typeof setTimeout> | null = null

const PANEL_TOP_RATIO = 0.48
const MAP_INTERACTIVE_THRESHOLD = 20

// --- Chart styles ---
const AXIS_STYLE = {
  label: { fill: 'rgba(240,237,232,0.5)', fontSize: 10 },
  line: { stroke: 'rgba(255,255,255,0.08)' },
  grid: { stroke: 'rgba(255,255,255,0.06)' },
}

// Fully opaque so the time-record dot blends perfectly with the background
const TOOLTIP_BG = '#1A1A1A'

const TOOLTIP_STYLE = {
  showCrosshairs: true,
  crosshairsStyle: { stroke: 'rgba(255,255,255,0.25)' },
  nameStyle: { fill: '#F0EDE8', fontSize: 10 },
  valueStyle: { fill: '#F0EDE8', fontSize: 10 },
  background: { fill: TOOLTIP_BG },
}

interface TooltipRecord {
  origin: Record<string, number | null>
  name: string
  value: string
  color: string
  [key: string]: unknown
}

function resolveTimeLabel(record: TooltipRecord): string {
  const idx = record?.origin?.idx
  return idx != null ? _timeLabels[Math.round(idx)] || '' : ''
}

function idxFormatter(val: number) {
  return _timeLabels[Math.round(val)] || ''
}

function computeConsumptionWhKm(
  energyKwh: number | undefined | null,
  distance: number | undefined | null,
): string {
  if (energyKwh == null || distance == null || distance <= 0) return '--'
  return Math.round(energyKwh * 1000 / distance) + ' Wh/km'
}

function computeRangeAchievement(
  distance: number | undefined | null,
  startRange: number | undefined | null,
  endRange: number | undefined | null,
): string {
  if (distance == null || startRange == null || endRange == null) return '--'
  const rangeUsed = startRange - endRange
  if (rangeUsed <= 0) return '--'
  return (distance / rangeUsed * 100).toFixed(1) + '%'
}

function avgOfNonNull(values: (number | undefined | null)[]): number | null {
  const valid = values.filter((v): v is number => v != null)
  if (valid.length === 0) return null
  return valid.reduce((s, v) => s + v, 0) / valid.length
}

function formatTimeHHmm(dateStr: string | undefined | null): string {
  if (!dateStr) return '--:--'
  return dateStr.slice(11, 16)
}

function formatDateMD(dateStr: string | undefined | null): string {
  if (!dateStr) return ''
  const month = parseInt(dateStr.slice(5, 7), 10)
  const day = parseInt(dateStr.slice(8, 10), 10)
  return `${month}月${day}日`
}

const SECTION_TABS = ['driving', 'speed', 'battery', 'tpms'] as const

Page({
  data: {
    drive: null as DriveDisplay | null,
    positions: [] as PositionInfo[],
    polyline: null as MapPolyline[] | null,
    markers: [] as MapMarker[],
    centerLat: 0,
    centerLng: 0,
    hasRoute: false,
    mapScale: 12,
    mapInteractive: true,
    mapOnTouch: false,
    hasSpeedChart: false,
    hasHistogramChart: false,
    hasBatteryTempChart: false,
    hasTpmsChart: false,
    loading: true,
    statusBarHeight: 0,
    navBarContentHeight: 44,
    navHeight: 88,
    activeTab: 'driving' as string,
    navBgVisible: false,

    renderSpeedChart() {
      if (_speedPowerData.length < 2) return null
      return createElement(
        Chart,
        { data: _speedPowerData },
        createElement(Axis, {
          field: 'idx', tickCount: 5, nice: false, range: [0, 1],
          formatter: idxFormatter, style: AXIS_STYLE,
        }),
        createElement(Axis, {
          field: 'speed', position: 'left', tickCount: 5, nice: true,
          style: { ...AXIS_STYLE, label: { fill: '#C8F542', fontSize: 10 } },
        }),
        createElement(Axis, {
          field: 'power', position: 'right', tickCount: 5, nice: true,
          style: { ...AXIS_STYLE, label: { fill: '#44FF88', fontSize: 10 }, grid: null },
        }),
        createElement(Line, { x: 'idx', y: 'speed', color: '#C8F542', connectNulls: true }),
        createElement(Line, { x: 'idx', y: 'power', color: '#44FF88', connectNulls: true }),
        createElement(Legend, {
          position: 'top', marker: 'line',
          nameStyle: { fill: 'rgba(240,237,232,0.8)', fontSize: 10 },
          items: [
            { name: '速度 (km/h)', color: '#C8F542' },
            { name: '功率 (kW)', color: '#44FF88' },
          ],
        }),
        createElement(Tooltip, {
          ...TOOLTIP_STYLE,
          onChange(records: TooltipRecord[]) {
            const first = records[0]
            if (!first) return
            const timeStr = resolveTimeLabel(first)
            const speed = first.origin.speed
            const power = first.origin.power
            records.length = 0
            records.push({
              ...first,
              name: timeStr,
              value: '',
              color: TOOLTIP_BG,
            })
            records.push({
              ...first,
              name: '速度',
              value: speed != null ? `${Math.round(speed)} km/h` : '--',
              color: '#C8F542',
            })
            records.push({
              ...first,
              name: '功率',
              value: power != null ? `${Math.round(power)} kW` : '--',
              color: '#44FF88',
            })
          },
        }),
      )
    },

    renderHistogramChart() {
      if (_histogramData.length < 2) return null
      return createElement(
        Chart,
        { data: _histogramData },
        createElement(Axis, {
          field: 'speed', style: AXIS_STYLE,
        }),
        createElement(Axis, {
          field: 'elapsed', tickCount: 5, nice: true,
          formatter: (v: number) => v.toFixed(0) + '%',
          style: AXIS_STYLE,
        }),
        createElement(Interval, {
          x: 'speed', y: 'elapsed',
          color: {
            field: 'elapsed',
            callback: (val: number) => {
              if (val >= 30) return '#FF4444'
              if (val >= 15) return '#FFD030'
              return '#C8F542'
            },
          },
        }),
        createElement(Tooltip, {
          ...TOOLTIP_STYLE,
          onChange(records: TooltipRecord[]) {
            const first = records[0]
            if (!first) return
            const origin = first.origin as Record<string, unknown>
            const spd = origin.speed as string
            const pct = origin.elapsed as number
            records.length = 0
            records.push({
              ...first,
              name: spd + ' km/h',
              value: pct.toFixed(1) + '%',
              color: '#C8F542',
            })
          },
        }),
      )
    },

    renderBatteryTempChart() {
      if (_batteryTempData.length < 2) return null
      return createElement(
        Chart,
        { data: _batteryTempData },
        createElement(Axis, {
          field: 'idx', tickCount: 5, nice: false, range: [0, 1],
          formatter: idxFormatter, style: AXIS_STYLE,
        }),
        createElement(Axis, {
          field: 'value', tickCount: 5, nice: true,
          formatter: (v: number) => v.toFixed(1) + '°',
          style: AXIS_STYLE,
        }),
        createElement(Line, {
          x: 'idx', y: 'value',
          color: ['type', ['#FF4444', '#44AAFF', '#C8F542']],
          connectNulls: true,
        }),
        createElement(Legend, {
          position: 'top', marker: 'line',
          nameStyle: { fill: 'rgba(240,237,232,0.8)', fontSize: 10 },
        }),
        createElement(Tooltip, {
          ...TOOLTIP_STYLE,
          onChange(records: TooltipRecord[]) {
            const first = records[0]
            if (!first) return
            const timeStr = resolveTimeLabel(first)
            const idx = (first.origin as Record<string, unknown>).idx as number | null
            const targetIdx = idx != null ? Math.round(idx) : -1
            const colorMap: Record<string, string> = {
              '电池最高温': '#FF4444', '电池最低温': '#44AAFF', '外温': '#C8F542',
            }
            records.length = 0
            records.push({
              ...first,
              name: timeStr,
              value: '',
              color: TOOLTIP_BG,
            })
            for (const d of _batteryTempData) {
              if (d.idx === targetIdx) {
                records.push({
                  ...first,
                  name: d.type,
                  value: d.value.toFixed(1) + '°C',
                  color: colorMap[d.type] || '#999',
                })
              }
            }
          },
        }),
      )
    },

    renderTpmsChart() {
      if (_tpmsData.length < 2) return null
      return createElement(
        Chart,
        { data: _tpmsData },
        createElement(Axis, {
          field: 'idx', tickCount: 5, nice: false, range: [0, 1],
          formatter: idxFormatter, style: AXIS_STYLE,
        }),
        createElement(Axis, {
          field: 'value', tickCount: 5, nice: true,
          formatter: (v: number) => v.toFixed(2), style: AXIS_STYLE,
        }),
        createElement(Line, {
          x: 'idx', y: 'value',
          color: ['type', ['#C8F542', '#44AAFF', '#FFD030', '#FF4444']],
          connectNulls: true,
        }),
        createElement(Legend, {
          position: 'top', marker: 'line',
          nameStyle: { fill: 'rgba(240,237,232,0.8)', fontSize: 10 },
        }),
        createElement(Tooltip, {
          ...TOOLTIP_STYLE,
          onChange(records: TooltipRecord[]) {
            const first = records[0]
            if (!first) return
            const timeStr = resolveTimeLabel(first)
            const idx = (first.origin as Record<string, unknown>).idx as number | null
            const targetIdx = idx != null ? Math.round(idx) : -1
            const colorMap: Record<string, string> = {
              '左前': '#C8F542', '右前': '#44AAFF', '左后': '#FFD030', '右后': '#FF4444',
            }
            records.length = 0
            records.push({
              ...first,
              name: timeStr,
              value: '',
              color: TOOLTIP_BG,
            })
            for (const d of _tpmsData) {
              if (d.idx === targetIdx) {
                records.push({
                  ...first,
                  name: d.type,
                  value: d.value.toFixed(2) + ' bar',
                  color: colorMap[d.type] || '#999',
                })
              }
            }
          },
        }),
      )
    },
  },

  onLoad(options: Record<string, string | undefined>) {
    const sysInfo = wx.getSystemInfoSync()
    const menuButton = wx.getMenuButtonBoundingClientRect()
    const statusBarHeight = sysInfo.statusBarHeight || 0
    const navBarContentHeight = (menuButton.top - statusBarHeight) * 2 + menuButton.height
    const navHeight = statusBarHeight + navBarContentHeight

    _windowHeight = sysInfo.windowHeight
    _panelPageTop = _windowHeight * PANEL_TOP_RATIO

    this.setData({ statusBarHeight, navBarContentHeight, navHeight })

    const id = Number(options.id)
    if (id) {
      this.loadDetail(id)
    } else {
      wx.showToast({ title: '无法打开该行程', icon: 'none' })
      this.setData({ loading: false })
    }
  },

  onPageScroll(e: { scrollTop: number }) {
    // --- Nav bar background ---
    const threshold = _panelPageTop - this.data.navHeight - 20
    const shouldShow = e.scrollTop > threshold
    if (shouldShow !== this.data.navBgVisible) {
      this.setData({ navBgVisible: shouldShow })
    }

    // --- Map interactivity: only when at top ---
    const shouldBeInteractive = e.scrollTop <= MAP_INTERACTIVE_THRESHOLD
    if (shouldBeInteractive !== this.data.mapInteractive) {
      this.setData({ mapInteractive: shouldBeInteractive })
    }

    // --- Tab auto-highlight ---
    if (_tabTimer) clearTimeout(_tabTimer)
    _tabTimer = setTimeout(() => this.updateActiveTab(), 50)
  },

  onMapTap() {
    if (!this.data.mapInteractive) {
      wx.pageScrollTo({ scrollTop: 0, duration: 200 })
    }
  },

  updateActiveTab() {
    const q = wx.createSelectorQuery()
    q.selectAll('.section-card').boundingClientRect()
    q.exec((res) => {
      const rects = res[0] as WechatMiniprogram.BoundingClientRectCallbackResult[]
      if (!rects || rects.length === 0) return
      const stickyTop = this.data.navHeight + 60
      let active = SECTION_TABS[0]
      for (let i = 0; i < Math.min(rects.length, SECTION_TABS.length); i++) {
        if (rects[i].top <= stickyTop) {
          active = SECTION_TABS[i]
        }
      }
      if (active !== this.data.activeTab) {
        this.setData({ activeTab: active })
      }
    })
  },

  onBack() {
    wx.navigateBack()
  },

  onMapTouchStart() {
    if (_mapTimer){
      clearTimeout(_mapTimer)
      _mapTimer = null
    }
    this.setData({
      mapOnTouch: true
    })
  },

  onMapTouchEnd() {
    if (_mapTimer){
      clearTimeout(_mapTimer)
    }
    _mapTimer = setTimeout(() => {
      this.setData({
        mapOnTouch: false
      })
    }, 400)
  },

  onTabTap(e: WechatMiniprogram.TouchEvent) {
    const tab = e.currentTarget.dataset.tab as string
    // this.setData({ activeTab: tab })

    const q = wx.createSelectorQuery()
    q.select(`#section-${tab}`).boundingClientRect()
    q.select('.tab-nav').boundingClientRect()
    q.selectViewport().scrollOffset()
    q.exec((res) => {
      const section = res[0] as WechatMiniprogram.BoundingClientRectCallbackResult | null
      const tabBar = res[1] as WechatMiniprogram.BoundingClientRectCallbackResult | null
      const viewport = res[2] as WechatMiniprogram.ScrollOffsetCallbackResult | null
      if (!section || !viewport) return
      const tabBarH = tabBar?.height || 44
      wx.pageScrollTo({
        scrollTop: viewport.scrollTop + section.top - this.data.navHeight - tabBarH,
        duration: 300,
      })
    })
  },

  async loadDetail(id: number) {
    this.setData({ loading: true })
    try {
      const res = await getDriveDetail(id)
      const drive = res.drive || ({} as DriveInfo)
      const positions = res.positions || []

      const batteryUsed = drive.start_battery_level != null && drive.end_battery_level != null
        ? drive.start_battery_level - drive.end_battery_level
        : null

      const avgFL = avgOfNonNull(positions.map((p) => p.tpms_pressure_fl))
      const avgFR = avgOfNonNull(positions.map((p) => p.tpms_pressure_fr))
      const avgRL = avgOfNonNull(positions.map((p) => p.tpms_pressure_rl))
      const avgRR = avgOfNonNull(positions.map((p) => p.tpms_pressure_rr))

      const hasTpmsData = positions.some((p) =>
        p.tpms_pressure_fl != null || p.tpms_pressure_fr != null ||
        p.tpms_pressure_rl != null || p.tpms_pressure_rr != null,
      )

      const avgModuleTempMax = avgOfNonNull(positions.map((p) => p.module_temp_max))
      const avgModuleTempMin = avgOfNonNull(positions.map((p) => p.module_temp_min))
      const avgOutsideTempPos = avgOfNonNull(positions.map((p) => p.outside_temp))

      const histogram = res.speed_histogram || []

      const durParts = durationParts(drive.duration_min)
      const dur = drive.duration_min
      let durPart1 = '--', durUnit1 = '', durPart2 = '', durUnit2 = ''
      if (dur != null) {
        if (dur < 60) { durPart1 = String(dur); durUnit1 = '分' }
        else {
          const h = Math.floor(dur / 60); const m = dur % 60
          durPart1 = String(h); durUnit1 = '时'
          if (m > 0) { durPart2 = String(m); durUnit2 = '分' }
        }
      }

      const distSplit = splitUnit(km(drive.distance))
      const battChange = batteryUsed != null
        ? `${(drive.end_battery_level ?? 0) - (drive.start_battery_level ?? 0)}`
        : '--'
      const energySplit = splitUnit(kwh(drive.energy_used_kwh))
      const speedMaxSplit = splitUnit(fmtSpeed(drive.speed_max))
      const speedAvgVal = res.speed_avg != null ? String(Math.round(res.speed_avg)) : '--'
      const rangeChangeVal = drive.start_rated_range_km != null && drive.end_rated_range_km != null
        ? (drive.end_rated_range_km - drive.start_rated_range_km).toFixed(1)
        : '--'
      const conSplit = splitUnit(computeConsumptionWhKm(drive.energy_used_kwh, drive.distance))
      const outsideSplit = splitUnit(temp(drive.outside_temp_avg))
      const insideSplit = splitUnit(temp(drive.inside_temp_avg))
      const powerMaxSplit = splitUnit(drive.power_max != null ? drive.power_max + ' kW' : '--')
      const powerMinSplit = splitUnit(drive.power_min != null ? drive.power_min + ' kW' : '--')
      const rangeAchieveSplit = splitUnit(computeRangeAchievement(
        drive.distance, drive.start_rated_range_km, drive.end_rated_range_km,
      ))
      const startBattSplit = splitUnit(drive.start_battery_level != null ? drive.start_battery_level + '%' : '--')
      const endBattSplit = splitUnit(drive.end_battery_level != null ? drive.end_battery_level + '%' : '--')

      const formatted: DriveDisplay = {
        ...drive,
        displayDistance: km(drive.distance),
        displayDistanceVal: distSplit.val,
        displayDistanceUnit: distSplit.unit,
        displayDuration: duration(drive.duration_min),
        displayDurationPart1: durPart1,
        displayDurationUnit1: durUnit1,
        displayDurationPart2: durPart2,
        displayDurationUnit2: durUnit2,
        displayBatteryChange: battChange === '--' ? '--' : battChange + '%',
        displayBatteryChangeVal: battChange,
        displayBatteryChangeUnit: battChange === '--' ? '' : '%',
        displayEnergyUsed: kwh(drive.energy_used_kwh),
        displayEnergyUsedVal: energySplit.val,
        displayEnergyUsedUnit: energySplit.unit,
        displaySpeedMax: fmtSpeed(drive.speed_max),
        displaySpeedMaxVal: speedMaxSplit.val,
        displaySpeedMaxUnit: speedMaxSplit.unit,
        displaySpeedAvg: res.speed_avg != null ? Math.round(res.speed_avg) + ' km/h' : '--',
        displaySpeedAvgVal: speedAvgVal,
        displaySpeedAvgUnit: speedAvgVal === '--' ? '' : 'km/h',
        displayRangeChange: rangeChangeVal === '--' ? '--' : rangeChangeVal + ' km',
        displayRangeChangeVal: rangeChangeVal,
        displayRangeChangeUnit: rangeChangeVal === '--' ? '' : 'km',
        displayConsumption: computeConsumptionWhKm(drive.energy_used_kwh, drive.distance),
        displayConsumptionVal: conSplit.val,
        displayConsumptionUnit: conSplit.unit,
        displayOutsideTemp: temp(drive.outside_temp_avg),
        displayOutsideTempVal: outsideSplit.val,
        displayOutsideTempUnit: outsideSplit.unit,
        displayInsideTemp: temp(drive.inside_temp_avg),
        displayInsideTempVal: insideSplit.val,
        displayInsideTempUnit: insideSplit.unit,
        displayPowerMax: drive.power_max != null ? drive.power_max + ' kW' : '--',
        displayPowerMaxVal: powerMaxSplit.val,
        displayPowerMaxUnit: powerMaxSplit.unit,
        displayPowerMin: drive.power_min != null ? drive.power_min + ' kW' : '--',
        displayPowerMinVal: powerMinSplit.val,
        displayPowerMinUnit: powerMinSplit.unit,
        displayRangeAchievement: computeRangeAchievement(
          drive.distance, drive.start_rated_range_km, drive.end_rated_range_km,
        ),
        displayRangeAchievementVal: rangeAchieveSplit.val,
        displayRangeAchievementUnit: rangeAchieveSplit.unit,
        displayStartBattery: drive.start_battery_level != null ? drive.start_battery_level + '%' : '--',
        displayStartBatteryVal: startBattSplit.val,
        displayStartBatteryUnit: startBattSplit.unit,
        displayEndBattery: drive.end_battery_level != null ? drive.end_battery_level + '%' : '--',
        displayEndBatteryVal: endBattSplit.val,
        displayEndBatteryUnit: endBattSplit.unit,
        displayTpmsAvgFLVal: pressure(avgFL, false),
        displayTpmsAvgFLUnit: avgFL != null ? 'bar' : '',
        displayTpmsAvgFRVal: pressure(avgFR, false),
        displayTpmsAvgFRUnit: avgFR != null ? 'bar' : '',
        displayTpmsAvgRLVal: pressure(avgRL, false),
        displayTpmsAvgRLUnit: avgRL != null ? 'bar' : '',
        displayTpmsAvgRRVal: pressure(avgRR, false),
        displayTpmsAvgRRUnit: avgRR != null ? 'bar' : '',
        displayModuleTempMaxVal: splitUnit(temp(avgModuleTempMax)).val,
        displayModuleTempMaxUnit: splitUnit(temp(avgModuleTempMax)).unit,
        displayModuleTempMinVal: splitUnit(temp(avgModuleTempMin)).val,
        displayModuleTempMinUnit: splitUnit(temp(avgModuleTempMin)).unit,
        displayOutsideTempPosAvgVal: splitUnit(temp(avgOutsideTempPos)).val,
        displayOutsideTempPosAvgUnit: splitUnit(temp(avgOutsideTempPos)).unit,
        displayStartTime: formatTimeHHmm(drive.start_date),
        displayEndTime: formatTimeHHmm(drive.end_date),
        displayStartDate: formatDateMD(drive.start_date),
        displayEndDate: formatDateMD(drive.end_date),
      }

      _histogramData = histogram.map((b) => ({
        speed: String(b.speed_kmh),
        elapsed: b.elapsed_pct,
      }))

      _timeLabels = positions.map((p) => p.date ? p.date.slice(11, 16) : '')
      _speedPowerData = positions.map((p, i) => ({
        idx: i,
        speed: p.speed ?? null,
        power: p.power ?? null,
      }))

      if (hasTpmsData) {
        _tpmsData = []
        for (let i = 0; i < positions.length; i++) {
          const p = positions[i]
          if (p.tpms_pressure_fl != null) _tpmsData.push({ idx: i, value: p.tpms_pressure_fl, type: '左前' })
          if (p.tpms_pressure_fr != null) _tpmsData.push({ idx: i, value: p.tpms_pressure_fr, type: '右前' })
          if (p.tpms_pressure_rl != null) _tpmsData.push({ idx: i, value: p.tpms_pressure_rl, type: '左后' })
          if (p.tpms_pressure_rr != null) _tpmsData.push({ idx: i, value: p.tpms_pressure_rr, type: '右后' })
        }
      } else {
        _tpmsData = []
      }

      const hasBatteryTempData = positions.some((p) =>
        p.module_temp_max != null || p.module_temp_min != null,
      )
      if (hasBatteryTempData) {
        _batteryTempData = []
        for (let i = 0; i < positions.length; i++) {
          const p = positions[i]
          if (p.module_temp_max != null) _batteryTempData.push({ idx: i, value: p.module_temp_max, type: '电池最高温' })
          if (p.module_temp_min != null) _batteryTempData.push({ idx: i, value: p.module_temp_min, type: '电池最低温' })
          if (p.outside_temp != null) _batteryTempData.push({ idx: i, value: p.outside_temp, type: '外温' })
        }
      } else {
        _batteryTempData = []
      }

      let polyline: MapPolyline[] | null = null
      const gcjPoints = positions.map((p) => wgs84ToGcj02(p.latitude, p.longitude))

      let mapScale = 12
      if (gcjPoints.length >= 2) {
        const segColors = positions.slice(0, -1).map((p, i) => {
          const avgSpeed = ((p.speed ?? 0) + (positions[i + 1].speed ?? 0)) / 2
          return speedToColor(avgSpeed)
        })
        polyline = []
        let curColor = segColors[0]
        let curPoints = [gcjPoints[0], gcjPoints[1]]
        for (let i = 1; i < segColors.length; i++) {
          if (segColors[i] === curColor) {
            curPoints.push(gcjPoints[i + 1])
          } else {
            polyline.push({ points: curPoints, color: curColor, width: 6 })
            curColor = segColors[i]
            curPoints = [gcjPoints[i], gcjPoints[i + 1]]
          }
        }
        polyline.push({ points: curPoints, color: curColor, width: 6 })
        polyline.push({ points: gcjPoints, color: '#00000001', width: 6, arrowLine: true })

        let minLat = Infinity
        let maxLat = -Infinity
        let minLng = Infinity
        let maxLng = -Infinity
        for (const p of gcjPoints) {
          if (p.latitude < minLat) minLat = p.latitude
          if (p.latitude > maxLat) maxLat = p.latitude
          if (p.longitude < minLng) minLng = p.longitude
          if (p.longitude > maxLng) maxLng = p.longitude
        }

        const latSpan = maxLat - minLat || 0.005
        const lngSpan = maxLng - minLng || 0.005
        const paddedSpan = Math.max(latSpan * 1.30, lngSpan * 1.30)
        const rawScale = Math.log2(320 / paddedSpan)
        mapScale = Math.min(17, Math.max(4, Math.round(rawScale)))
      }

      const centerLat = gcjPoints.length >= 2
        ? gcjPoints.reduce((s, p) => s + p.latitude, 0) / gcjPoints.length
        + ((Math.max(...gcjPoints.map((p) => p.latitude)) - Math.min(...gcjPoints.map((p) => p.latitude))) * 0.10)
        : gcjPoints.length === 1 ? gcjPoints[0].latitude : 0
      const centerLng = gcjPoints.length > 0
        ? gcjPoints.reduce((s, p) => s + p.longitude, 0) / gcjPoints.length
        : 0

      const markers: MapMarker[] = []
      if (positions.length >= 2) {
        let maxSpeed = 0
        let maxIdx = 0
        for (let i = 0; i < positions.length; i++) {
          const s = positions[i].speed ?? 0
          if (s > maxSpeed) { maxSpeed = s; maxIdx = i }
        }
        if (maxSpeed > 0) {
          const pt = gcjPoints[maxIdx]
          markers.push({
            id: 1,
            latitude: pt.latitude,
            longitude: pt.longitude,
            iconPath: '/assets/marker-speed.png',
            width: 12,
            height: 12,
            anchor: { x: 0.5, y: 0.5 },
            callout: {
              content: `🚀 ${Math.round(maxSpeed)} km/h`,
              display: 'ALWAYS',
              color: '#C8F542',
              bgColor: 'rgba(17,17,17,0.8)',
              borderRadius: 8,
              borderWidth: 1,
              borderColor: '#C8F542',
              padding: 8,
              fontSize: 14,
            },
          })
        }
      }

      this.setData({
        drive: formatted,
        positions,
        polyline,
        markers,
        centerLat,
        centerLng,
        hasRoute: positions.length >= 2,
        hasSpeedChart: positions.length >= 2,
        hasHistogramChart: _histogramData.length >= 2,
        hasBatteryTempChart: positions.length >= 2 && hasBatteryTempData,
        hasTpmsChart: positions.length >= 2 && hasTpmsData,
        mapScale,
      })
    } catch (err: unknown) {
      wx.showToast({
        title: (err as Error).message || '加载失败',
        icon: 'none',
      })
    } finally {
      this.setData({ loading: false })
    }
  },
})
