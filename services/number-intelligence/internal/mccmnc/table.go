package mccmnc

// NetworkInfo holds operator metadata for a given MCC+MNC pair.
type NetworkInfo struct {
	MCC         string
	MNC         string
	NetworkName string
	CountryCode string
	CountryName string
}

var table = map[string]NetworkInfo{
	"310410": {"310", "410", "AT&T", "US", "United States"},
	"310260": {"310", "260", "T-Mobile", "US", "United States"},
	"310120": {"310", "120", "Sprint", "US", "United States"},
	"234030": {"234", "030", "EE", "GB", "United Kingdom"},
	"234020": {"234", "020", "Three UK", "GB", "United Kingdom"},
	"520001": {"520", "001", "AIS", "TH", "Thailand"},
	"520015": {"520", "015", "DTAC", "TH", "Thailand"},
	"525001": {"525", "001", "Singtel", "SG", "Singapore"},
	"525005": {"525", "005", "StarHub", "SG", "Singapore"},
	"404010": {"404", "010", "Airtel India", "IN", "India"},
	"404020": {"404", "020", "Vodafone India", "IN", "India"},
	"404045": {"404", "045", "Airtel India", "IN", "India"},
	"505001": {"505", "001", "Telstra", "AU", "Australia"},
	"505003": {"505", "003", "Vodafone AU", "AU", "Australia"},
	"208010": {"208", "010", "Orange France", "FR", "France"},
	"262001": {"262", "001", "T-Mobile DE", "DE", "Germany"},
	"460000": {"460", "000", "China Mobile", "CN", "China"},
	"460001": {"460", "001", "China Unicom", "CN", "China"},
	"440010": {"440", "010", "NTT Docomo", "JP", "Japan"},
	"440020": {"440", "020", "SoftBank", "JP", "Japan"},
}

// Lookup returns the NetworkInfo for the given MCC+MNC pair.
func Lookup(mcc, mnc string) (NetworkInfo, bool) {
	info, ok := table[mcc+mnc]
	return info, ok
}

// LookupByKey accepts a combined 6-digit MCCMNC key.
func LookupByKey(mccmnc string) (NetworkInfo, bool) {
	info, ok := table[mccmnc]
	return info, ok
}
