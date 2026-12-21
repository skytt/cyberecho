// Mirrors backend idl/*.proto — single source of truth for data shapes

// auth.proto

interface WechatLoginReq {
  code: string
}

interface WechatLoginResp {
  token: string
  user_id: number
  nickname: string
  tesla_bound: boolean
}

interface RefreshResp {
  token: string
}

interface CreateTeslaBindSessionReq {
  region: string
}

interface CreateTeslaBindSessionResp {
  session_id: string
  bind_url: string
}

interface TeslaBindSession {
  session_id: string
  status: 'authorizing' | 'binding' | 'succeeded' | 'failed' | 'expired'
  cars?: TeslaBindCar[]
  error_message?: string
}

interface TeslaBindCar {
  id: number
  vin: string
  name: string
  model: string
}

interface FleetPairingURLResp {
  pairing_url: string
  vin: string
}

interface ConfigureFleetTelemetryResp {
  use_fleet_telemetry: boolean
  telemetry_endpoint: string
}

// car.proto

interface CarInfo {
  id: number
  eid: number
  vin: string
  name: string
  model: string
  trim_badging: string
  exterior_color: string
  wheel_type: string
  efficiency: number
  api_type: string
}

interface ListCarsResp {
  cars: CarInfo[]
  active_car_id?: number
}

interface SyncCarsResp {
  cars: CarInfo[]
  active_car_id?: number
}

interface SummaryChargingInfo {
  charger_power?: number
  charger_voltage?: number
  charger_current?: number
  charger_phases?: number
  charge_energy_added?: number
}

interface SummaryDrivingInfo {
  speed?: number
  power?: number
}

interface CarSummary {
  vin: string
  name: string
  model: string
  trim_badging: string
  marketing_name: string
  exterior_color: string
  wheel_type: string
  spoiler_type: string
  efficiency: number

  state: 'online' | 'asleep' | 'offline' | 'driving' | 'charging' | 'updating'
  since?: string

  latitude?: number
  longitude?: number

  battery_level?: number
  ideal_range_km?: number
  est_range_km?: number
  rated_range_km?: number

  charging?: SummaryChargingInfo
  driving?: SummaryDrivingInfo

  outside_temp?: number
  inside_temp?: number

  odometer?: number

  version?: string

  tpms_pressure_fl?: number
  tpms_pressure_fr?: number
  tpms_pressure_rl?: number
  tpms_pressure_rr?: number

  // Since last charge stats (may not be returned by API)
  km_since_last_charge?: number
  consumption_since_last_wh_per_km?: number
}

// charge.proto

interface ChargingProcessInfo {
  id: number
  start_date: string
  end_date?: string
  charge_energy_added?: number
  start_battery_level?: number
  end_battery_level?: number
  start_rated_range_km?: number
  end_rated_range_km?: number
  duration_min?: number
  cost?: number
  address: string
  latitude?: number
  longitude?: number
  charge_type: string
  outside_temp_avg?: number
  charge_energy_used?: number
  efficiency?: number
}

interface ChargePoint {
  id: number
  date: string
  battery_level?: number
  charger_power?: number
  charge_energy_added?: number
  charger_voltage?: number
  charger_current?: number
  outside_temp?: number
}

interface ListChargesResp {
  charges: ChargingProcessInfo[]
  total: number
}

interface ChargeDetailResp {
  charging_process: ChargingProcessInfo
  charges: ChargePoint[]
}

// drive.proto

interface DriveInfo {
  id: number
  start_date: string
  end_date?: string
  distance?: number
  duration_min?: number
  speed_max?: number
  start_rated_range_km?: number
  end_rated_range_km?: number
  start_km?: number
  end_km?: number
  start_address: string
  end_address: string
  start_battery_level?: number
  end_battery_level?: number
  outside_temp_avg?: number
  inside_temp_avg?: number
  power_max?: number
  power_min?: number
  energy_used_kwh?: number
}

interface PositionInfo {
  id: number
  date: string
  latitude: number
  longitude: number
  speed?: number
  power?: number
  battery_level?: number
  outside_temp?: number
  inside_temp?: number
  tpms_pressure_fl?: number
  tpms_pressure_fr?: number
  tpms_pressure_rl?: number
  tpms_pressure_rr?: number
  module_temp_max?: number
  module_temp_min?: number
}

interface ListDrivesResp {
  drives: DriveInfo[]
  total: number
}

interface SpeedHistogramBucket {
  speed_kmh: number
  elapsed_pct: number
  time_sec: number
}

interface DriveDetailResp {
  drive: DriveInfo
  positions: PositionInfo[]
  speed_histogram?: SpeedHistogramBucket[]
  speed_avg?: number
}

// geofence.proto

interface GeofenceInfo {
  id: number
  name: string
  latitude: number
  longitude: number
  radius: number
  billing_type?: string
  cost_per_unit?: number
  session_fee?: number
}

interface CreateGeofenceReq {
  name: string
  latitude: number
  longitude: number
  radius: number
  billing_type?: string
  cost_per_unit?: number
  session_fee?: number
}

// settings.proto

interface CarSettings {
  suspend_min: number
  suspend_after_idle_min: number
  req_not_unlocked: boolean
  free_supercharging: boolean
  use_streaming_api: boolean
  use_fleet_telemetry: boolean
  enabled: boolean
  default_cost_per_kwh?: number
}

interface UpdateSettingsReq {
  default_cost_per_kwh?: number
}

// stats.proto

interface BatteryHealthPoint {
  date: string
  odometer: number
  estimated_kwh: number
}

interface BatteryHealthSummary {
  original_capacity_kwh: number
  current_capacity_kwh: number
  health_pct: number
  capacity_loss_kwh: number
  original_range_km: number
  current_range_km: number
  range_loss_km: number
  history: BatteryHealthPoint[]
}

interface MileageMonth {
  month: string
  km: number
}

interface StatsOverview {
  total_drives: number
  total_distance: number
  total_charges: number
  total_energy: number
  current_odometer: number
  days_since_first: number
}

interface DriveRangeStats {
  drive_count: number
  total_distance_km: number
  total_duration_min: number
  total_energy_used_kwh: number
  avg_consumption_wh_per_km: number
  peak_power_kw: number
  avg_power_kw: number
  charge_count: number
  charge_energy_added_kwh: number
}

interface ChargeRangeStats {
  charge_count: number
  total_energy_kwh: number
  total_cost: number
  ac_count: number
  ac_energy_kwh: number
  ac_duration_min: number
  dc_count: number
  dc_energy_kwh: number
  dc_duration_min: number
}

