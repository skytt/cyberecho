import { createTeslaBindSession, getTeslaBindSession } from '../../utils/api'
import { setTeslaBound } from '../../utils/auth'

Page({
  data: {
    step: 'region' as 'region' | 'auth' | 'error',
    region: 'cn',
    creating: false,
    checking: false,
    bindURL: '',
    sessionId: '',
    errorMessage: '',
  },

  onSelectRegion(e: WechatMiniprogram.TouchEvent) {
    this.setData({ region: e.currentTarget.dataset.region })
  },

  async onStartBind() {
    const { region } = this.data
    if (!region) return

    this.setData({ creating: true })
    try {
      const resp = await createTeslaBindSession(region)
      this.setData({
        step: 'auth',
        sessionId: resp.session_id,
        bindURL: resp.bind_url,
        creating: false,
      })
    } catch {
      this.setData({ creating: false })
    }
  },

  onCopyURL() {
    wx.setClipboardData({
      data: this.data.bindURL,
      success: () => wx.showToast({ title: '已复制', icon: 'success' }),
    })
  },

  async onCheckBind() {
    this.setData({ checking: true })
    try {
      const session = await getTeslaBindSession(this.data.sessionId)

      if (session.status === 'succeeded') {
        setTeslaBound(true)
        wx.showToast({ title: '绑定成功', icon: 'success' })
        setTimeout(() => wx.navigateBack(), 1500)
        return
      }

      if (session.status === 'failed') {
        this.setData({
          step: 'error',
          errorMessage: session.error_message ?? '绑定失败，请重试',
          checking: false,
        })
        return
      }

      if (session.status === 'expired') {
        this.setData({
          step: 'error',
          errorMessage: '会话已过期，请重新开始',
          checking: false,
        })
        return
      }

      wx.showToast({
        title: '尚未完成授权，请先在浏览器中完成 Tesla 登录',
        icon: 'none',
        duration: 2500,
      })
    } catch {
      // api.ts already shows toast on error
    }
    this.setData({ checking: false })
  },

  onRetry() {
    this.setData({
      step: 'region',
      region: 'cn',
      creating: false,
      checking: false,
      bindURL: '',
      sessionId: '',
      errorMessage: '',
    })
  },
})
