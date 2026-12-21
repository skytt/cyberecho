package convert

import (
	"time"

	carpb "github.com/skytt/cyberecho/server/biz/model/car"
	chargepb "github.com/skytt/cyberecho/server/biz/model/charge"
	drivepb "github.com/skytt/cyberecho/server/biz/model/drive"
	gfpb "github.com/skytt/cyberecho/server/biz/model/geofence"
	settingspb "github.com/skytt/cyberecho/server/biz/model/settings"
	statspb "github.com/skytt/cyberecho/server/biz/model/stats"
	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/repository"
)

func CarToProto(c *model.Car) *carpb.CarInfo {
	return &carpb.CarInfo{
		Id:            c.ID,
		Eid:           c.EID,
		Vin:           c.VIN,
		Name:          c.Name,
		Model:         c.Model,
		TrimBadging:   c.TrimBadging,
		ExteriorColor: c.ExteriorColor,
		WheelType:     c.WheelType,
		Efficiency:    c.Efficiency,
		ApiType:       c.APIType,
	}
}

func CarsToProto(cars []model.Car) []*carpb.CarInfo {
	out := make([]*carpb.CarInfo, len(cars))
	for i := range cars {
		out[i] = CarToProto(&cars[i])
	}
	return out
}

func DriveToProto(d *model.Drive) *drivepb.DriveInfo {
	info := &drivepb.DriveInfo{
		Id:                d.ID,
		StartDate:         d.StartDate.Format(time.RFC3339),
		Distance:          d.Distance,
		StartRatedRangeKm: d.StartRatedRangeKm,
		EndRatedRangeKm:   d.EndRatedRangeKm,
		StartKm:           d.StartKm,
		EndKm:             d.EndKm,
		StartAddress:      d.StartAddress,
		EndAddress:        d.EndAddress,
		OutsideTempAvg:    d.OutsideTempAvg,
		InsideTempAvg:     d.InsideTempAvg,
		EnergyUsedKwh:     d.EnergyUsedKWh,
	}
	if d.EndDate != nil {
		t := d.EndDate.Format(time.RFC3339)
		info.EndDate = &t
	}
	info.DurationMin = intToInt32Ptr(d.DurationMin)
	info.SpeedMax = intToInt32Ptr(d.SpeedMax)
	info.PowerMax = intToInt32Ptr(d.PowerMax)
	info.PowerMin = intToInt32Ptr(d.PowerMin)
	info.StartBatteryLevel = intToInt32Ptr(d.StartBatteryLevel)
	info.EndBatteryLevel = intToInt32Ptr(d.EndBatteryLevel)
	return info
}

func DrivesToProto(drives []model.Drive) []*drivepb.DriveInfo {
	out := make([]*drivepb.DriveInfo, len(drives))
	for i := range drives {
		out[i] = DriveToProto(&drives[i])
	}
	return out
}

func PositionToProto(p *model.Position) *drivepb.PositionInfo {
	info := &drivepb.PositionInfo{
		Id:             p.ID,
		Date:           p.Date.Format(time.RFC3339),
		Latitude:       p.Latitude,
		Longitude:      p.Longitude,
		OutsideTemp:    p.OutsideTemp,
		InsideTemp:     p.InsideTemp,
		TpmsPressureFl: p.TpmsPressureFL,
		TpmsPressureFr: p.TpmsPressureFR,
		TpmsPressureRl: p.TpmsPressureRL,
		TpmsPressureRr: p.TpmsPressureRR,
		ModuleTempMax:  p.ModuleTempMax,
		ModuleTempMin:  p.ModuleTempMin,
	}
	info.Speed = intToInt32Ptr(p.Speed)
	info.Power = intToInt32Ptr(p.Power)
	info.BatteryLevel = intToInt32Ptr(p.BatteryLevel)
	return info
}

func PositionsToProto(positions []model.Position) []*drivepb.PositionInfo {
	out := make([]*drivepb.PositionInfo, len(positions))
	for i := range positions {
		out[i] = PositionToProto(&positions[i])
	}
	return out
}

func ChargingProcessToProto(cp *model.ChargingProcess) *chargepb.ChargingProcessInfo {
	info := &chargepb.ChargingProcessInfo{
		Id:                cp.ID,
		StartDate:         cp.StartDate.Format(time.RFC3339),
		ChargeEnergyAdded: cp.ChargeEnergyAdded,
		ChargeEnergyUsed:  cp.ChargeEnergyUsed,
		StartRatedRangeKm: cp.StartRatedRangeKm,
		EndRatedRangeKm:   cp.EndRatedRangeKm,
		Cost:              cp.Cost,
		Address:           cp.Address,
		Latitude:          cp.Latitude,
		Longitude:         cp.Longitude,
		ChargeType:        cp.ChargeType,
		OutsideTempAvg:    cp.OutsideTempAvg,
		Efficiency:        cp.Efficiency,
	}
	if cp.EndDate != nil {
		t := cp.EndDate.Format(time.RFC3339)
		info.EndDate = &t
	}
	info.StartBatteryLevel = intToInt32Ptr(cp.StartSOC)
	info.EndBatteryLevel = intToInt32Ptr(cp.EndSOC)
	info.DurationMin = intToInt32Ptr(cp.DurationMin)
	return info
}

func ChargingProcessesToProto(cps []model.ChargingProcess) []*chargepb.ChargingProcessInfo {
	out := make([]*chargepb.ChargingProcessInfo, len(cps))
	for i := range cps {
		out[i] = ChargingProcessToProto(&cps[i])
	}
	return out
}

func ChargeToProto(c *model.Charge) *chargepb.ChargePoint {
	pt := &chargepb.ChargePoint{
		Id:                c.ID,
		Date:              c.Date.Format(time.RFC3339),
		ChargeEnergyAdded: c.ChargeEnergyAdded,
		OutsideTemp:       c.OutsideTemp,
	}
	pt.BatteryLevel = intToInt32Ptr(c.BatteryLevel)
	pt.ChargerPower = intToInt32Ptr(c.ChargerPower)
	pt.ChargerVoltage = intToInt32Ptr(c.ChargerVoltage)
	pt.ChargerCurrent = intToInt32Ptr(c.ChargerActualCurrent)
	return pt
}

func ChargesToProto(charges []model.Charge) []*chargepb.ChargePoint {
	out := make([]*chargepb.ChargePoint, len(charges))
	for i := range charges {
		out[i] = ChargeToProto(&charges[i])
	}
	return out
}

func GeofenceToProto(g *model.Geofence) *gfpb.GeofenceInfo {
	return &gfpb.GeofenceInfo{
		Id:          g.ID,
		Name:        g.Name,
		Latitude:    g.Latitude,
		Longitude:   g.Longitude,
		Radius:      int32(g.Radius),
		BillingType: g.BillingType,
		CostPerUnit: g.CostPerUnit,
		SessionFee:  g.SessionFee,
	}
}

func GeofencesToProto(gfs []model.Geofence) []*gfpb.GeofenceInfo {
	out := make([]*gfpb.GeofenceInfo, len(gfs))
	for i := range gfs {
		out[i] = GeofenceToProto(&gfs[i])
	}
	return out
}

func SettingsToProto(cs *model.CarSettings) *settingspb.GetSettingsResp {
	return &settingspb.GetSettingsResp{
		SuspendMin:          int32(cs.SuspendMin),
		SuspendAfterIdleMin: int32(cs.SuspendAfterIdleMin),
		ReqNotUnlocked:      cs.ReqNotUnlocked,
		FreeSupercharging:   cs.FreeSupercharging,
		UseStreamingApi:     cs.UseStreamingAPI,
		UseFleetTelemetry:   cs.UseFleetTelemetry,
		Enabled:             cs.Enabled,
		DefaultCostPerKwh:   cs.DefaultCostPerKWh,
	}
}

func BatteryHealthToProto(points []repository.BatteryHealthPoint) []*statspb.BatteryHealthPoint {
	out := make([]*statspb.BatteryHealthPoint, len(points))
	for i, p := range points {
		out[i] = &statspb.BatteryHealthPoint{
			Date:         p.Date,
			Odometer:     p.Odometer,
			EstimatedKwh: p.EstimatedKWh,
		}
	}
	return out
}

func MileageToProto(stats []repository.MileageStat) []*statspb.MileageMonth {
	out := make([]*statspb.MileageMonth, len(stats))
	for i, s := range stats {
		out[i] = &statspb.MileageMonth{
			Month: s.Month,
			Km:    s.Distance,
		}
	}
	return out
}

func OverviewToProto(s *repository.OverviewStats) *statspb.OverviewResp {
	return &statspb.OverviewResp{
		TotalDrives:     int32(s.TotalDrives),
		TotalDistance:   s.TotalDistance,
		TotalCharges:    int32(s.TotalCharges),
		TotalEnergy:     s.TotalEnergy,
		CurrentOdometer: s.CurrentOdo,
		DaysSinceFirst:  int32(s.DaysSinceFirst),
	}
}

func intToInt32Ptr(v *int) *int32 {
	if v == nil {
		return nil
	}
	n := int32(*v)
	return &n
}
