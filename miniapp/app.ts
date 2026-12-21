import { login } from './utils/auth'

App<IAppOption>({
  globalData: {
    userInfo: null,
    carId: null,
  },

  onLaunch() {
    login()
  },
})
