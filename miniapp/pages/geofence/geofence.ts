import { listGeofences, createGeofence, deleteGeofence } from '../../utils/api'
import { cost } from '../../utils/format'

interface GeofenceForm {
  name: string
  radius: string
  billing_type_index: number
  billing_type: string
  cost_per_unit: string
}

interface BillingTypeOption {
  value: string
  label: string
}

interface GeofenceDisplay extends GeofenceInfo {
  cost_display: string
}

Page({
  data: {
    geofences: [] as GeofenceDisplay[],
    loading: true,
    error: null as string | null,
    showAddForm: false,
    form: {
      name: '',
      radius: '',
      billing_type_index: 0,
      billing_type: 'per_kwh',
      cost_per_unit: '',
    } as GeofenceForm,
    billingTypes: [
      { value: 'per_kwh', label: '按电量 (kWh)' },
      { value: 'per_minute', label: '按分钟' },
      { value: 'flat', label: '固定费用' },
    ] as BillingTypeOption[],
  },

  onLoad() {
    this.loadGeofences()
  },

  onShow() {
    this.loadGeofences()
  },

  async loadGeofences() {
    this.setData({ loading: true, error: null })
    try {
      const res = await listGeofences()
      const geofences: GeofenceDisplay[] = (res || []).map((g) => ({
        ...g,
        cost_display: cost(g.cost_per_unit),
      }))
      this.setData({ geofences, loading: false })
    } catch (err) {
      this.setData({
        loading: false,
        error: (err as Error).message || '加载失败',
      })
    }
  },

  onAddTap() {
    this.setData({
      showAddForm: true,
      form: {
        name: '',
        radius: '',
        billing_type_index: 0,
        billing_type: 'per_kwh',
        cost_per_unit: '',
      },
    })
  },

  onAddFormInput(e: WechatMiniprogram.CustomEvent) {
    const field = e.currentTarget.dataset.field as keyof GeofenceForm
    const value = e.detail.value as string
    this.setData({
      form: { ...this.data.form, [field]: value },
    })
  },

  onBillingTypeChange(e: WechatMiniprogram.CustomEvent) {
    const index = parseInt(e.detail.value as string, 10)
    const types = this.data.billingTypes
    const billing_type = types[index]?.value || 'per_kwh'
    this.setData({
      form: {
        ...this.data.form,
        billing_type_index: index,
        billing_type,
      },
    })
  },

  async onAddSubmit() {
    const { name, radius, billing_type, cost_per_unit } = this.data.form
    if (!name || !radius || cost_per_unit === '') {
      wx.showToast({ title: '请填写完整', icon: 'none' })
      return
    }
    const r = parseFloat(radius)
    const c = parseFloat(cost_per_unit)
    if (isNaN(r) || isNaN(c)) {
      wx.showToast({ title: '请输入有效数字', icon: 'none' })
      return
    }
    try {
      const loc = await this.getCurrentLocation()
      await createGeofence({
        name,
        radius: r,
        billing_type,
        cost_per_unit: c,
        latitude: loc.latitude,
        longitude: loc.longitude,
      })
      wx.showToast({ title: '添加成功' })
      this.setData({ showAddForm: false })
      this.loadGeofences()
    } catch (err) {
      wx.showToast({ title: (err as Error).message || '添加失败', icon: 'none' })
    }
  },

  onAddCancel() {
    this.setData({ showAddForm: false })
  },

  getCurrentLocation(): Promise<{ latitude: number; longitude: number }> {
    return new Promise((resolve, reject) => {
      wx.getLocation({
        type: 'wgs84',
        success: (res) => resolve(res),
        fail: reject,
      })
    })
  },

  onDelete(e: WechatMiniprogram.CustomEvent) {
    const id = e.currentTarget.dataset.id as string
    wx.showModal({
      title: '删除围栏',
      content: '确定要删除此地理围栏吗？',
      success: async (res) => {
        if (!res.confirm) return
        try {
          await deleteGeofence(id)
          wx.showToast({ title: '已删除' })
          this.loadGeofences()
        } catch (err) {
          wx.showToast({ title: (err as Error).message || '删除失败', icon: 'none' })
        }
      },
    })
  },
})
