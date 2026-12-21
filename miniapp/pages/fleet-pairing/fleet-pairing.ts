import { getFleetPairingURL, configureFleetTelemetry } from '../../utils/api'

Page({
  data: {
    step: 'pairing' as 'pairing' | 'success' | 'error',
    pairingURL: '',
    vin: '',
    loadError: '',
    configuring: false,
    errorMessage: '',
  },

  onLoad() {
    this.loadPairingURL()
  },

  async loadPairingURL() {
    try {
      const resp = await getFleetPairingURL()
      this.setData({
        pairingURL: resp.pairing_url,
        vin: resp.vin,
      })
    } catch (e) {
      this.setData({ loadError: (e as Error).message })
    }
  },

  onCopyURL() {
    wx.setClipboardData({
      data: this.data.pairingURL,
      success: () => wx.showToast({ title: '已复制', icon: 'success' }),
    })
  },

  async onPairingDone() {
    this.setData({ configuring: true })
    try {
      await configureFleetTelemetry()
      this.setData({ step: 'success', configuring: false })
    } catch (e) {
      this.setData({
        step: 'error',
        errorMessage: (e as Error).message,
        configuring: false,
      })
    }
  },

  onRetry() {
    this.setData({ step: 'pairing', errorMessage: '' })
  },

  onDone() {
    wx.switchTab({ url: '/pages/index/index' })
  },
})
