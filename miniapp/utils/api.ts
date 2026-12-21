import { config } from '../config/config'
import { getToken, clearToken, login } from './auth'

interface ApiEnvelope<T> {
  code: number
  message: string
  data: T
}

interface RequestOptions {
  silent?: boolean
}

function request<T>(method: 'GET' | 'POST' | 'PUT' | 'DELETE', path: string, data?: object, opts?: RequestOptions): Promise<T> {
  return new Promise((resolve, reject) => {
    const token = getToken()
    wx.request({
      url: `${config.baseUrl}${path}`,
      method,
      data,
      header: {
        'Content-Type': 'application/json',
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      success(res) {
        if (res.statusCode === 401) {
          clearToken()
          login()
          reject(new Error('unauthorized'))
          return
        }
        const body = res.data as ApiEnvelope<T>
        if (res.statusCode >= 400 || body.code !== 0) {
          const msg = body.message || `request failed: ${res.statusCode}`
          if (!opts?.silent) wx.showToast({ title: msg, icon: 'none' })
          reject(new Error(msg))
          return
        }
        resolve(body.data)
      },
      fail(err) {
        if (!opts?.silent) wx.showToast({ title: '网络错误', icon: 'none' })
        reject(new Error(err.errMsg))
      },
    })
  })
}

// --- Auth ---

export function wechatLogin(code: string) {
  return request<WechatLoginResp>('POST', '/api/v1/auth/wechat-login', { code })
}

export function createTeslaBindSession(region: string) {
  return request<CreateTeslaBindSessionResp>('POST', '/api/v1/auth/tesla/bind-sessions', { region })
}

export function getTeslaBindSession(sessionId: string) {
  return request<TeslaBindSession>('GET', `/api/v1/auth/tesla/bind-sessions/${sessionId}`)
}

export function getFleetPairingURL() {
  return request<FleetPairingURLResp>('GET', '/api/v1/car/fleet/pairing-url')
}

export function configureFleetTelemetry() {
  return request<ConfigureFleetTelemetryResp>('POST', '/api/v1/car/settings/fleet-telemetry/configure')
}

// --- Car ---

export function listCars() {
  return request<ListCarsResp>('GET', '/api/v1/cars')
}

export function selectCar(id: number) {
  return request<void>('POST', `/api/v1/cars/select/${id}`)
}

export function syncCars() {
  return request<SyncCarsResp>('POST', '/api/v1/cars/sync')
}

export function getCarSummary() {
  return request<CarSummary>('GET', '/api/v1/car/summary')
}

// --- Charge ---

export function listCharges(page: number, pageSize: number) {
  return request<ListChargesResp>('GET', `/api/v1/car/charges?page=${page}&page_size=${pageSize}`)
}

export function getChargeDetail(id: number) {
  return request<ChargeDetailResp>('GET', `/api/v1/car/charges/${id}`)
}

export function updateChargeCost(id: number, cost: number) {
  return request<void>('PUT', `/api/v1/car/charges/${id}/cost`, { cost })
}

// --- Drive ---

export function listDrives(page: number, pageSize: number) {
  return request<ListDrivesResp>('GET', `/api/v1/car/drives?page=${page}&page_size=${pageSize}`)
}

export function getDriveDetail(id: number) {
  return request<DriveDetailResp>('GET', `/api/v1/car/drives/${id}`)
}

// --- Geofence ---

export function listGeofences() {
  return request<GeofenceInfo[]>('GET', '/api/v1/geofences')
}

export function createGeofence(data: CreateGeofenceReq) {
  return request<GeofenceInfo>('POST', '/api/v1/geofences', data)
}

export function updateGeofence(id: number, data: CreateGeofenceReq) {
  return request<GeofenceInfo>('PUT', `/api/v1/geofences/${id}`, data)
}

export function deleteGeofence(id: number) {
  return request<void>('DELETE', `/api/v1/geofences/${id}`)
}

// --- Settings ---

export function getSettings() {
  return request<CarSettings>('GET', '/api/v1/car/settings')
}

export function updateSettings(data: UpdateSettingsReq) {
  return request<void>('PUT', '/api/v1/car/settings', data)
}

// --- Stats ---

export function getBatteryHealthSummary(opts?: RequestOptions) {
  return request<BatteryHealthSummary>('GET', '/api/v1/car/stats/battery', undefined, opts)
}

export function getEfficiency() {
  return request<{ wh_per_km: number }>('GET', '/api/v1/car/stats/efficiency')
}

export function getMileage() {
  return request<MileageMonth[]>('GET', '/api/v1/car/stats/mileage')
}

export function getOverview() {
  return request<StatsOverview>('GET', '/api/v1/car/stats/overview')
}

export function getChargeRangeStats(from: string, to: string, opts?: RequestOptions) {
  return request<ChargeRangeStats>('GET', `/api/v1/car/stats/charges?from=${from}&to=${to}`, undefined, opts)
}

export function getDriveRangeStats(from: string, to: string, mode: 'brief' | 'full' = 'full', opts?: RequestOptions) {
  return request<DriveRangeStats>('GET', `/api/v1/car/stats/drives?from=${from}&to=${to}&mode=${mode}`, undefined, opts)
}

export function getTodayStats(opts?: RequestOptions) {
  const now = new Date()
  const today = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`
  return getDriveRangeStats(today, today, 'full', opts)
}
