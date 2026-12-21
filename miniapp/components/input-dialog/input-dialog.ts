Component({
  properties: {
    visible: { type: Boolean, value: false },
    title: { type: String, value: '' },
    placeholder: { type: String, value: '请输入' },
    prefix: { type: String, value: '' },
    suffix: { type: String, value: '' },
    hint: { type: String, value: '' },
    value: { type: String, value: '' },
    confirmText: { type: String, value: '确定' },
    cancelText: { type: String, value: '取消' },
  },

  data: {
    inputVal: '',
  },

  observers: {
    'visible, value'(visible: boolean) {
      if (visible) {
        this.setData({ inputVal: this.data.value })
      }
    },
  },

  methods: {
    onInput(e: WechatMiniprogram.CustomEvent) {
      this.setData({ inputVal: e.detail.value as string })
    },

    onCancel() {
      this.triggerEvent('cancel')
    },

    onConfirm() {
      this.triggerEvent('confirm', { value: this.data.inputVal })
    },

    onMaskTap() {
      this.triggerEvent('cancel')
    },

    noop() {},
  },
})
