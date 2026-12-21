import { getSettings, updateSettings, listCars } from '../../utils/api'
import { onLogin, isTeslaBound } from '../../utils/auth'

interface CarInfo {
  id: number
  name: string
  model: string
  year?: string
  version?: string
}

Page({
  data: {
    teslaBound: false,
    hasCar: false,
    carName: '',
    carModel: '',
    useFleetTelemetry: false,
    defaultCostPerKWh: '',
    showCostDialog: false,
    costInputVal: '',
    loading: true,
  },

  onLoad() {
    onLogin(() => this.loadData())
  },

  onShow() {
    if (!this.data.loading) {
      this.loadData()
    }
  },

  async loadData() {
    this.setData({ loading: true })
    const bound = isTeslaBound()
    try {
      if (!bound) {
        this.setData({ teslaBound: false, hasCar: false, loading: false })
        return
      }
      const [settings, carsResp] = await Promise.all([
        getSettings().catch(() => null),
        listCars().catch(() => null),
      ])
      const activeCarId = carsResp?.active_car_id
      const car = carsResp?.cars?.find((c: CarInfo) => c.id === activeCarId) || carsResp?.cars?.[0]
      this.setData({
        teslaBound: true,
        hasCar: (carsResp?.cars?.length ?? 0) > 0,
        carName: car?.name ?? '',
        carModel: car?.model ?? '',
        useFleetTelemetry: settings?.use_fleet_telemetry ?? false,
        defaultCostPerKWh: settings?.default_cost_per_kwh ? String(settings.default_cost_per_kwh) : '',
        loading: false,
      })
    } catch {
      this.setData({ loading: false })
    }
  },

  onCostTap() {
    this.setData({
      showCostDialog: true,
      costInputVal: this.data.defaultCostPerKWh,
    })
  },

  onCostCancel() {
    this.setData({ showCostDialog: false })
  },

  onCostConfirm(e: WechatMiniprogram.CustomEvent) {
    const raw = (e.detail?.value as string ?? '').trim()
    const prev = this.data.defaultCostPerKWh
    if (raw === prev) {
      this.setData({ showCostDialog: false })
      return
    }
    if (raw === '') {
      this.setData({ defaultCostPerKWh: '', showCostDialog: false })
      updateSettings({ default_cost_per_kwh: 0 }).catch(() => {
        this.setData({ defaultCostPerKWh: prev })
        wx.showToast({ title: '保存失败', icon: 'none' })
      })
      return
    }
    const val = parseFloat(raw)
    if (isNaN(val) || val <= 0) {
      wx.showToast({ title: '请输入有效电价', icon: 'none' })
      return
    }
    this.setData({ defaultCostPerKWh: raw, showCostDialog: false })
    updateSettings({ default_cost_per_kwh: val }).catch(() => {
      this.setData({ defaultCostPerKWh: prev })
      wx.showToast({ title: '保存失败', icon: 'none' })
    })
  },

  onTeslaBind() {
    wx.navigateTo({ url: '/pages/tesla-bind/tesla-bind' })
  },

  onCarSwitchTap() {
    wx.navigateTo({ url: '/pages/cars/cars' })
  },

  onFleetPairing() {
    wx.navigateTo({ url: '/pages/fleet-pairing/fleet-pairing' })
  },
})
