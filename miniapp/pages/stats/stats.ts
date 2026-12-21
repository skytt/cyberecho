import { getOverview, getEfficiency, getMileage } from '../../utils/api'
import { km, kwh } from '../../utils/format'

interface OverviewDisplay {
  total_drives: number | string
  total_distance_km: string
  total_charges: number | string
  total_energy_kwh: string
  current_odometer_km: string
  days_since_first: number | string
}

interface EfficiencyDisplay {
  wh_per_km_display: string
}

interface MileageItem {
  month: string
  km_display: string
}

Page({
  data: {
    overview: null as OverviewDisplay | null,
    efficiency: null as EfficiencyDisplay | null,
    mileage: [] as MileageItem[],
    loading: true,
    error: null as string | null,
  },

  onLoad() {
    this.loadData()
  },

  onPullDownRefresh() {
    this.loadData().then(() => wx.stopPullDownRefresh())
  },

  async loadData() {
    this.setData({ loading: true, error: null })
    try {
      const [overviewRaw, efficiencyRaw, mileageRaw] = await Promise.all([
        getOverview(),
        getEfficiency(),
        getMileage(),
      ])
      const overview: OverviewDisplay = {
        total_drives: overviewRaw.total_drives ?? '--',
        total_distance_km: km(overviewRaw.total_distance),
        total_charges: overviewRaw.total_charges ?? '--',
        total_energy_kwh: kwh(overviewRaw.total_energy),
        current_odometer_km: km(overviewRaw.current_odometer),
        days_since_first: overviewRaw.days_since_first ?? '--',
      }
      const efficiency: EfficiencyDisplay = {
        wh_per_km_display:
          efficiencyRaw.wh_per_km != null
            ? `${efficiencyRaw.wh_per_km} Wh/km`
            : '--',
      }
      const mileage: MileageItem[] = (mileageRaw || []).map((m) => ({
        month: m.month,
        km_display: km(m.km),
      }))
      this.setData({
        overview,
        efficiency,
        mileage,
        loading: false,
      })
    } catch (err) {
      this.setData({
        loading: false,
        error: (err as Error).message || '加载失败',
      })
    }
  },
})
