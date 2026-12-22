package subgen

import "slices"

// Shadowrocket has no published description of its links. This is what its App Store release notes
// name, with the version that brought it: AnyTLS 2.2.65, VLESS Encryption 2.2.78, mieru and XHTTP
// 2.2.81. Where the notes say nothing, the panel offers nothing.

// rocketTransports lists, for each transport, the protocols Shadowrocket is offered over it.
var rocketTransports = map[string][]string{
	TransportRaw:         {KindVLESS, KindVMess, KindTrojan},
	TransportWS:          {KindVLESS, KindVMess, KindTrojan},
	TransportGRPC:        {KindVLESS, KindVMess, KindTrojan},
	TransportHTTPUpgrade: {KindVLESS, KindVMess, KindTrojan},
	TransportXHTTP:       {KindVLESS},
}

// rocketWhy says why Shadowrocket is not offered an endpoint that has a link, or "".
func rocketWhy(e Endpoint) string {
	if e.Kind != KindVLESS && e.Kind != KindVMess && e.Kind != KindTrojan {
		return "" // no transport to choose: having a link is enough
	}
	switch t := e.transport(); {
	case e.reality() && e.Kind == KindTrojan:
		return whyTrojanReality
	case e.reality() && t != TransportRaw, !slices.Contains(rocketTransports[t], e.Kind):
		return whyTransport
	}
	return ""
}
