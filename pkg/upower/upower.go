package upower

import (
	"fmt"

	"github.com/godbus/dbus/v5"
)

const (
	BusName         = "org.freedesktop.UPower"
	ObjectPath      = "/org/freedesktop/UPower"
	InterfaceName   = "org.freedesktop.UPower"
	DeviceInterface = "org.freedesktop.UPower.Device"
)

type DeviceState uint32

const (
	StateUnknown DeviceState = iota
	StateCharging
	StateDischarging
	StateEmpty
	StateFullyCharged
	StatePendingCharge
	StatePendingDischarge
)

func (s DeviceState) String() string {
	switch s {
	case StateCharging:
		return "Charging"
	case StateDischarging:
		return "Discharging"
	case StateEmpty:
		return "Empty"
	case StateFullyCharged:
		return "Fully Charged"
	case StatePendingCharge:
		return "Pending Charge"
	case StatePendingDischarge:
		return "Pending Discharge"
	default:
		return "Unknown"
	}
}

type Technology uint32

const (
	TechnologyUnknown Technology = iota
	TechnologyLithiumIon
	TechnologyLithiumPolymer
	TechnologyLithiumIronPhosphate
	TechnologyLeadAcid
	TechnologyNickelCadmium
	TechnologyNickelMetalHydride
)

func (t Technology) String() string {
	switch t {
	case TechnologyLithiumIon:
		return "Li-ion"
	case TechnologyLithiumPolymer:
		return "Li-polymer"
	case TechnologyLithiumIronPhosphate:
		return "Li-iron-phosphate"
	case TechnologyLeadAcid:
		return "Lead-acid"
	case TechnologyNickelCadmium:
		return "Nickel-cadmium"
	case TechnologyNickelMetalHydride:
		return "Nickel-metal-hydride"
	default:
		return "Unknown"
	}
}

type BatteryInfo struct {
	Path             string
	Vendor           string
	Model            string
	Serial           string
	Technology       Technology
	State            DeviceState
	Percentage       float64
	Energy           float64 // Wh
	EnergyFull       float64 // Wh
	EnergyFullDesign float64 // Wh
	EnergyRate       float64 // W
	Voltage          float64 // V
	TimeToEmpty      int64   // seconds
	TimeToFull       int64   // seconds
	Capacity         float64 // percentage
	Temperature      float64 // Celsius
}

type Client struct {
	conn *dbus.Conn
}

func NewClient() (*Client, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("failed to connect to system bus: %w", err)
	}
	return &Client{conn: conn}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) EnumerateDevices() ([]dbus.ObjectPath, error) {
	obj := c.conn.Object(BusName, ObjectPath)
	var devices []dbus.ObjectPath
	err := obj.Call(InterfaceName+".EnumerateDevices", 0).Store(&devices)
	if err != nil {
		return nil, fmt.Errorf("failed to enumerate devices: %w", err)
	}
	return devices, nil
}

func (c *Client) GetDisplayDevice() (dbus.ObjectPath, error) {
	obj := c.conn.Object(BusName, ObjectPath)
	var path dbus.ObjectPath
	err := obj.Call(InterfaceName+".GetDisplayDevice", 0).Store(&path)
	if err != nil {
		return "", fmt.Errorf("failed to get display device: %w", err)
	}
	return path, nil
}

func (c *Client) GetBatteryInfo(path dbus.ObjectPath) (*BatteryInfo, error) {
	obj := c.conn.Object(BusName, path)

	props := []string{
		"Vendor", "Model", "Serial", "Technology", "State", "Percentage",
		"Energy", "EnergyFull", "EnergyFullDesign", "EnergyRate", "Voltage",
		"TimeToEmpty", "TimeToFull", "Capacity", "Temperature",
	}

	info := &BatteryInfo{Path: string(path)}
	var notNull bool
	for _, prop := range props {
		val, err := obj.GetProperty(DeviceInterface + "." + prop)
		if err != nil {
			// Some properties might not be available on all devices
			continue
		}
		notNull = true
		switch prop {
		case "Vendor":
			info.Vendor = val.Value().(string)
		case "Model":
			info.Model = val.Value().(string)
		case "Serial":
			info.Serial = val.Value().(string)
		case "Technology":
			info.Technology = Technology(val.Value().(uint32))
		case "State":
			info.State = DeviceState(val.Value().(uint32))
		case "Percentage":
			info.Percentage = val.Value().(float64)
		case "Energy":
			info.Energy = val.Value().(float64)
		case "EnergyFull":
			info.EnergyFull = val.Value().(float64)
		case "EnergyFullDesign":
			info.EnergyFullDesign = val.Value().(float64)
		case "EnergyRate":
			info.EnergyRate = val.Value().(float64)
		case "Voltage":
			info.Voltage = val.Value().(float64)
		case "TimeToEmpty":
			info.TimeToEmpty = val.Value().(int64)
		case "TimeToFull":
			info.TimeToFull = val.Value().(int64)
		case "Capacity":
			info.Capacity = val.Value().(float64)
		case "Temperature":
			info.Temperature = val.Value().(float64)
		}
	}

	if !notNull {
		return nil, fmt.Errorf("no valid properties found for device at path %s", path)
	}
	return info, nil
}

type HistoryItem struct {
	Time  uint32
	Value float64
	State uint32
}

func (c *Client) GetHistory(path dbus.ObjectPath, historyType string, timespan uint32) ([]HistoryItem, error) {
	obj := c.conn.Object(BusName, path)
	var history [][]interface{}
	// GetHistory (type: s, timespan: u, resolution: u)
	err := obj.Call(DeviceInterface+".GetHistory", 0, historyType, timespan, uint32(120)).Store(&history)
	if err != nil {
		return nil, fmt.Errorf("failed to get history: %w", err)
	}

	result := make([]HistoryItem, len(history))
	for i, item := range history {
		if len(item) >= 3 {
			result[i] = HistoryItem{
				Time:  item[0].(uint32),
				Value: item[1].(float64),
				State: item[2].(uint32),
			}
		}
	}
	return result, nil
}
