import { listCars, selectCar, syncCars } from '../../utils/api'
import { isTeslaBound } from '../../utils/auth'

Page({
  data: {
    cars: [] as CarInfo[],
    activeId: 0,
    loading: true,
    syncing: false,
    teslaBound: false,
  },

  onShow() {
    this.setData({ teslaBound: isTeslaBound() })
    this.loadCars()
  },

  async loadCars() {
    this.setData({ loading: true })
    try {
      const res = await listCars()
      this.setData({
        cars: res?.cars || [],
        activeId: res?.active_car_id || 0,
        loading: false,
      })
    } catch {
      this.setData({ loading: false })
    }
  },

  async onSelectCar(e: WechatMiniprogram.CustomEvent) {
    const id = Number(e.currentTarget.dataset.id)
    if (id === this.data.activeId) return
    try {
      await selectCar(id)
      this.setData({ activeId: id })
      wx.navigateBack()
    } catch {}
  },

  async onSyncCars() {
    if (this.data.syncing) return
    this.setData({ syncing: true })
    try {
      const res = await syncCars()
      this.setData({
        cars: res?.cars || [],
        activeId: res?.active_car_id || 0,
      })
      wx.showToast({ title: '同步完成', icon: 'success' })
    } catch {
      // api.ts already shows toast
    } finally {
      this.setData({ syncing: false })
    }
  },

  onGoBind() {
    wx.navigateTo({ url: '/pages/tesla-bind/tesla-bind' })
  },
})
