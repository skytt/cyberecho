import { getChargeDetail, updateChargeCost } from '../../utils/api'
import { kwh, duration, durationParts, temp } from '../../utils/format'
import { wgs84ToGcj02 } from '../../utils/coord'
import { createElement, Chart, Line, Axis, Legend, Tooltip } from '@antv/f2'

/** Split "12.3 km" → { val: "12.3", unit: "km" } */
function splitUnit(s: string): { val: string; unit: string } {
  const m = s.match(/^(-?[\d.]+)\s*(.*)$/)
  if (!m) return { val: s, unit: '' }
  return { val: m[1], unit: m[2] }
}

interface ChargeDisplay extends ChargingProcessInfo {
  displayEnergy: string
  displayEnergyVal: string
  displayEnergyUnit: string
  displayBatteryChange: string
  displayDuration: string
  displayDurationPart1: string
  displayDurationUnit1: string
  displayDurationPart2: string
  displayDurationUnit2: string
  displayMaxPower: string
  displayMaxPowerVal: string
  displayMaxPowerUnit: string
  displayEnergyUsed: string
  displayEnergyUsedVal: string
  displayEnergyUsedUnit: string
  displayEfficiency: string
  displayEfficiencyVal: string
  displayEfficiencyUnit: string
  displayOutsideTemp: string
  displayOutsideTempVal: string
  displayOutsideTempUnit: string
  displayCost: string
}

interface MapMarker {
  id: number
  latitude: number
  longitude: number
  iconPath?: string
  width: number
  height: number
}

let _chargeChartData: Array<{ idx: number; battery: number | null; power: number | null }> = []
let _chargeTimeLabels: string[] = []

const AXIS_STYLE = {
  label: { fill: 'rgba(240,237,232,0.5)', fontSize: 10 },
  line: { stroke: 'rgba(255,255,255,0.08)' },
  grid: { stroke: 'rgba(255,255,255,0.06)' },
}

const TOOLTIP_STYLE = {
  showCrosshairs: true,
  crosshairsStyle: { stroke: 'rgba(255,255,255,0.25)' },
  nameStyle: { fill: '#F0EDE8', fontSize: 10 },
  valueStyle: { fill: '#F0EDE8', fontSize: 10 },
  background: { fill: 'rgba(26,26,26,0.95)' },
  showXTip: true,
  xTipTextStyle: { fontSize: 10, fill: '#fff' },
  xTipBackground: {
    radius: '4px',
    fill: 'rgba(26,26,26,0.9)',
    padding: ['4px', '8px'],
    marginLeft: '-50%',
    marginTop: '6px',
  },
}

interface TooltipRecord {
  origin: Record<string, number | null>
  name: string
  value: string
  color: string
  [key: string]: unknown
}

function chargeIdxFormatter(val: number) {
  return _chargeTimeLabels[Math.round(val)] || ''
}

Page({
  data: {
    chargingProcess: null as ChargeDisplay | null,
    loading: true,
    hasChart: false,
    hasLocation: false,
    locationLat: 0,
    locationLng: 0,
    markers: [] as MapMarker[],
    showCostDialog: false,
    costInputVal: '',

    renderChargeChart() {
      if (_chargeChartData.length < 2) return null
      return createElement(
        Chart,
        { data: _chargeChartData },
        createElement(Axis, {
          field: 'idx',
          tickCount: 5,
          nice: false,
          range: [0, 1],
          formatter: chargeIdxFormatter,
          style: AXIS_STYLE,
        }),
        createElement(Axis, {
          field: 'battery',
          position: 'left',
          tickCount: 5,
          nice: true,
          formatter: (v: number) => `${Math.round(v)}%`,
          style: { ...AXIS_STYLE, label: { fill: '#44AAFF', fontSize: 10 } },
        }),
        createElement(Axis, {
          field: 'power',
          position: 'right',
          tickCount: 5,
          nice: true,
          style: {
            ...AXIS_STYLE,
            label: { fill: '#C8F542', fontSize: 10 },
            grid: null,
          },
        }),
        createElement(Line, { x: 'idx', y: 'battery', color: '#44AAFF', connectNulls: true }),
        createElement(Line, { x: 'idx', y: 'power', color: '#C8F542', connectNulls: true }),
        createElement(Legend, {
          position: 'top',
          marker: 'line',
          nameStyle: { fill: 'rgba(240,237,232,0.8)', fontSize: 10 },
          items: [
            { name: '电量 (%)', color: '#44AAFF' },
            { name: '功率 (kW)', color: '#C8F542' },
          ],
        }),
        createElement(Tooltip, {
          ...TOOLTIP_STYLE,
          xTip(_text: string, record: TooltipRecord) {
            const idx = record?.origin?.idx
            return idx != null ? _chargeTimeLabels[Math.round(idx)] || '' : ''
          },
          onChange(records: TooltipRecord[]) {
            const first = records[0]
            if (!first) return
            const origin = first.origin
            records.length = 0
            records.push(
              {
                ...first,
                name: '电量',
                value: origin.battery != null ? String(Math.round(origin.battery)) : '--',
                color: '#44AAFF',
              },
              {
                ...first,
                name: '功率',
                value: origin.power != null ? String(origin.power) : '--',
                color: '#C8F542',
              },
            )
          },
        }),
      )
    },
  },

  onLoad(options: Record<string, string | undefined>) {
    const id = Number(options.id)
    if (id) {
      this.loadDetail(id)
    } else {
      wx.showToast({ title: '无法打开充电记录', icon: 'none' })
      this.setData({ loading: false })
    }
  },

  onEditCost() {
    const cp = this.data.chargingProcess
    this.setData({
      showCostDialog: true,
      costInputVal: cp?.cost != null ? cp.displayCost : '',
    })
  },

  onCostCancel() {
    this.setData({ showCostDialog: false })
  },

  async onCostConfirm(e: WechatMiniprogram.CustomEvent) {
    const raw = (e.detail?.value as string ?? '').trim()
    if (!raw) {
      this.setData({ showCostDialog: false })
      return
    }
    const val = parseFloat(raw)
    if (isNaN(val) || val < 0) {
      wx.showToast({ title: '请输入有效金额', icon: 'none' })
      return
    }
    const cp = this.data.chargingProcess
    if (!cp) return
    try {
      await updateChargeCost(cp.id, val)
      this.setData({
        showCostDialog: false,
        'chargingProcess.cost': val,
        'chargingProcess.displayCost': val.toFixed(2),
      })
      wx.showToast({ title: '已保存', icon: 'success' })
    } catch {
      wx.showToast({ title: '保存失败', icon: 'none' })
    }
  },

  async loadDetail(id: number) {
    this.setData({ loading: true })
    try {
      const res = await getChargeDetail(id)
      const cp = res.charging_process || (res as { charge?: ChargingProcessInfo }).charge || ({} as ChargingProcessInfo)
      const chargePoints = res.charges || []

      const powers = chargePoints
        .map((p) => p.charger_power)
        .filter((v): v is number => v != null)
      const maxPower = powers.length > 0 ? Math.max(...powers) : null
      const durParts = durationParts(cp.duration_min)
      const dur = cp.duration_min
      let durPart1 = '--', durUnit1 = '', durPart2 = '', durUnit2 = ''
      if (dur != null) {
        if (dur < 60) { durPart1 = String(dur); durUnit1 = '分' }
        else {
          const h = Math.floor(dur / 60); const m = dur % 60
          durPart1 = String(h); durUnit1 = '时'
          if (m > 0) { durPart2 = String(m); durUnit2 = '分' }
        }
      }

      const energySplit = splitUnit(kwh(cp.charge_energy_added))
      const maxPowerStr = maxPower != null ? maxPower.toFixed(1) + ' kW' : '--'
      const maxPowerSplit = splitUnit(maxPowerStr)
      const energyUsedSplit = splitUnit(kwh(cp.charge_energy_used))
      const effVal = cp.efficiency != null ? (cp.efficiency * 100).toFixed(0) : '--'
      const outsideSplit = splitUnit(temp(cp.outside_temp_avg))

      const formatted: ChargeDisplay = {
        ...cp,
        displayEnergy: kwh(cp.charge_energy_added),
        displayEnergyVal: energySplit.val,
        displayEnergyUnit: energySplit.unit,
        displayBatteryChange: cp.start_battery_level != null && cp.end_battery_level != null
          ? `${cp.start_battery_level}% → ${cp.end_battery_level}%`
          : '--',
        displayDuration: duration(cp.duration_min),
        displayDurationPart1: durPart1,
        displayDurationUnit1: durUnit1,
        displayDurationPart2: durPart2,
        displayDurationUnit2: durUnit2,
        displayMaxPower: maxPowerStr,
        displayMaxPowerVal: maxPowerSplit.val,
        displayMaxPowerUnit: maxPowerSplit.unit,
        displayEnergyUsed: kwh(cp.charge_energy_used),
        displayEnergyUsedVal: energyUsedSplit.val,
        displayEnergyUsedUnit: energyUsedSplit.unit,
        displayEfficiency: effVal === '--' ? '--' : effVal + '%',
        displayEfficiencyVal: effVal,
        displayEfficiencyUnit: effVal === '--' ? '' : '%',
        displayOutsideTemp: temp(cp.outside_temp_avg),
        displayOutsideTempVal: outsideSplit.val,
        displayOutsideTempUnit: outsideSplit.unit,
        displayCost: cp.cost != null ? cp.cost.toFixed(2) : '',
      }

      const hasLocation = cp.latitude != null && cp.longitude != null
      let locationLat = 0
      let locationLng = 0
      let markers: MapMarker[] = []

      if (hasLocation) {
        const gcj = wgs84ToGcj02(cp.latitude!, cp.longitude!)
        locationLat = gcj.latitude
        locationLng = gcj.longitude
        markers = [{
          id: 1,
          latitude: gcj.latitude,
          longitude: gcj.longitude,
          iconPath: '/assets/marker-charge.png',
          width: 24,
          height: 32,
        }]
      }

      _chargeTimeLabels = chargePoints.map((p) => p.date ? p.date.slice(11, 16) : '')
      _chargeChartData = chargePoints.map((p, i) => ({
        idx: i,
        battery: p.battery_level ?? null,
        power: p.charger_power ?? null,
      }))

      this.setData({
        chargingProcess: formatted,
        hasChart: chargePoints.length >= 2,
        hasLocation,
        locationLat,
        locationLng,
        markers,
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
