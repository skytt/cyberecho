/// <reference path="./models.d.ts" />

interface IAppOption {
  globalData: {
    userInfo: UserInfo | null
    carId: number | null
  }
}

interface UserInfo {
  user_id: number
  nickname: string
  tesla_bound: boolean
}
