import { wechatLogin } from './api'

const TOKEN_KEY = 'cyberecho_token'
const USER_KEY = 'cyberecho_user'

type Callback = () => void

let authenticated = false
let pending: Callback[] = []

export function getToken(): string | null {
  return wx.getStorageSync<string>(TOKEN_KEY) || null
}

export function setToken(token: string): void {
  wx.setStorageSync(TOKEN_KEY, token)
}

export function clearToken(): void {
  wx.removeStorageSync(TOKEN_KEY)
}

export function getUser(): UserInfo | null {
  return wx.getStorageSync<UserInfo>(USER_KEY) || null
}

export function setUser(user: UserInfo): void {
  wx.setStorageSync(USER_KEY, user)
}

export function clearUser(): void {
  wx.removeStorageSync(USER_KEY)
}

export function isTeslaBound(): boolean {
  const user = getUser()
  return user?.tesla_bound ?? false
}

export function setTeslaBound(bound: boolean): void {
  const user = getUser()
  if (user) {
    user.tesla_bound = bound
    setUser(user)
  }
}

export function login(): void {
  if (getToken()) {
    authenticated = true
    flush()
    return
  }
  wx.login({
    success: (res) => {
      if (!res.code) return
      wechatLogin(res.code).then((data) => {
        setToken(data.token)
        setUser({ user_id: data.user_id, nickname: data.nickname, tesla_bound: data.tesla_bound })
        authenticated = true
        flush()
      })
    },
  })
}

export function onLogin(cb: Callback): void {
  if (authenticated) {
    cb()
    return
  }
  pending.push(cb)
}

function flush(): void {
  const cbs = pending
  pending = []
  cbs.forEach((cb) => cb())
}
