package refs

import (
	"encoding/json"
	"regexp"
	"slices"
)

type overrides map[int]any

// A routed, unconnected boundary without a saved value may use the inner
// widget. A nil override (external link or explicit null) is different.
type useInnerValue struct{}
type proxyKey struct{ node, name string }
type destination struct{ node, slot int }
type binding struct {
	selected   []any
	outgoing   map[int]overrides
	overridden bool
}

var widgetName = regexp.MustCompile(`_name[0-9]*(_[0-9]+)?$`)

func widget(input object) bool {
	switch text(input["type"]) {
	case "COMBO", "STRING", "BOOLEAN", "FLOAT", "INT":
		return true
	}
	return input["widget"] != nil || input["widgetId"] != nil || widgetName.MatchString(text(input["name"]))
}

func at(a []any, i int) any {
	if i >= 0 && i < len(a) {
		return a[i]
	}
	return nil
}

func slotIndex(raw any) int {
	n, ok := raw.(json.Number)
	if !ok {
		return -1
	}
	i, err := n.Int64()
	if err != nil || i < 0 || i > 16384 {
		return -1
	}
	return int(i)
}

// Key destinations by node position, not ID. This also works when the only
// remaining evidence of a connection is linkIds and the loader's input.link.
func (r *resolver) routes(def object) (map[int][]destination, error) {
	nodes, ports, links := array(def["nodes"]), array(def["inputs"]), array(def["links"])
	if err := r.spend(len(nodes) + len(ports) + len(links)); err != nil {
		return nil, err
	}
	slots := make(map[string]int)
	for i, raw := range ports {
		ids := array(obj(raw)["linkIds"])
		if err := r.spend(len(ids)); err != nil {
			return nil, err
		}
		for _, l := range ids {
			if k := id(l); k != "" {
				slots[k] = i
			}
		}
	}
	positions := make(map[string]int)
	for i, raw := range nodes {
		if key := id(obj(raw)["id"]); key != "" {
			positions[key] = i
		}
	}
	boundary := id(obj(def["inputNode"])["id"])
	if boundary == "" {
		boundary = "-10"
	}
	targets := make(map[int][]destination)
	for _, raw := range links {
		l := obj(raw)
		key, from, to := id(l["id"]), id(l["origin_id"]), id(l["target_id"])
		out, in := slotIndex(l["origin_slot"]), slotIndex(l["target_slot"])
		if a := array(raw); len(a) >= 5 {
			key, from, to = id(a[0]), id(a[1]), id(a[3])
			out, in = slotIndex(a[2]), slotIndex(a[4])
		}
		port, known := slots[key]
		if !known {
			if from != boundary || out < 0 {
				continue
			}
			port = out
		}
		if n, ok := positions[to]; ok && in >= 0 {
			targets[port] = append(targets[port], destination{n, in})
			delete(slots, key)
		}
	}
	for n, raw := range nodes {
		inputs := array(obj(raw)["inputs"])
		if err := r.spend(len(inputs)); err != nil {
			return nil, err
		}
		for i, input := range inputs {
			if port, ok := slots[id(obj(input)["link"])]; ok {
				targets[port] = append(targets[port], destination{n, i})
			}
		}
	}
	return targets, nil
}

// Each promoted value travels to the actual loader. Ordinary sockets do not
// consume a saved widget index. Linked widgets still occupy their old slot.
func (r *resolver) bind(node, def object, incoming overrides) (binding, error) {
	var b binding
	inputs, ports := array(node["inputs"]), array(def["inputs"])
	values := node["widgets_values"]
	if def == nil && len(inputs) == 0 && len(incoming) == 0 {
		if values != nil {
			b.selected = []any{values}
		}
		return b, nil
	}
	var targets map[int][]destination
	var entries []any
	proxies := make(map[proxyKey]int)
	if def != nil {
		var err error
		targets, err = r.routes(def)
		if err != nil {
			return b, err
		}
		b.outgoing = make(map[int]overrides)
		entries = array(obj(node["properties"])["proxyWidgets"])
		if err := r.spend(len(entries)); err != nil {
			return b, err
		}
		for index, raw := range entries {
			entry := array(raw)
			if len(entry) >= 2 && id(entry[0]) != "" && text(entry[1]) != "" {
				proxies[proxyKey{id(entry[0]), text(entry[1])}] = index
			}
		}
	}
	count := max(len(inputs), len(ports))
	for k := range incoming {
		count = max(count, k+1)
	}
	for k := range targets {
		count = max(count, k+1)
	}
	if err := r.spend(count + len(inputs) + len(array(values)) + len(obj(values))); err != nil {
		return b, err
	}
	byName := make(map[string]object)
	portNames := make(map[string]bool)
	for _, raw := range ports {
		if name := text(obj(raw)["name"]); name != "" {
			portNames[name] = true
		}
	}
	for _, raw := range inputs {
		if name := text(obj(raw)["name"]); name != "" {
			byName[name] = obj(raw)
		}
	}
	used := make(map[string]bool)
	usedIndex := make(map[int]bool)
	index := 0
	for i := 0; i < count; i++ {
		port := obj(at(ports, i))
		input := byName[text(port["name"])]
		// Some instances serialize only a subset of the definition's ports.
		// Do not consume an input twice when it belongs to a later named port.
		if next := obj(at(inputs, i)); input == nil && !portNames[text(next["name"])] {
			input = next
		}
		to := targets[i]
		value, connected := incoming[i]
		if !connected && !widget(input) && !widget(port) && !slices.ContainsFunc(to, func(t destination) bool {
			child := obj(at(array(def["nodes"]), t.node))
			return widget(obj(at(array(child["inputs"]), t.slot)))
		}) {
			continue
		}
		// A proxy list uses display order, which can differ from port order.
		// A legacy source ID of -1 names an input on the host itself.
		portName := text(port["name"])
		if portName == "" {
			portName = text(input["name"])
		}
		position := index
		// An unlisted port must not consume another proxy's saved value.
		if len(proxies) > 0 && index < len(entries) {
			position = -1
		}
		if idx, ok := proxies[proxyKey{"-1", portName}]; ok {
			position = idx
		} else if len(proxies) > 0 {
			for _, target := range to {
				child := obj(at(array(def["nodes"]), target.node))
				socket := obj(at(array(child["inputs"]), target.slot))
				name := text(obj(socket["widget"])["name"])
				if name == "" {
					name = text(socket["name"])
				}
				if idx, ok := proxies[proxyKey{id(child["id"]), name}]; ok {
					position = idx
					break
				}
			}
		}
		var saved any
		hasSaved := false
		if named := obj(values); named != nil {
			for _, key := range []string{text(obj(input["widget"])["name"]), text(input["name"]), text(port["name"])} {
				if v, ok := named[key]; key != "" && ok {
					saved = v
					hasSaved = true
					used[key] = true
					break
				}
			}
		} else if position >= 0 {
			saved = at(array(values), position)
			hasSaved = position < len(array(values))
			usedIndex[position] = true
		}
		index++
		_, useSaved := value.(useInnerValue)
		if useSaved || !connected && input["link"] == nil {
			value = saved
			if len(to) > 0 && !hasSaved {
				value = useInnerValue{}
			}
		} else {
			b.overridden = true
		}
		if len(to) == 0 {
			if value != nil {
				b.selected = append(b.selected, value)
			}
			continue
		}
		b.overridden = true
		for _, target := range to {
			if b.outgoing[target.node] == nil {
				b.outgoing[target.node] = make(overrides)
			}
			b.outgoing[target.node][target.slot] = value
		}
	}
	// Preserve the remaining widgets, including custom on/off switches.
	switch typed := values.(type) {
	case []any:
		for i, v := range typed {
			if !usedIndex[i] {
				b.selected = append(b.selected, v)
			}
		}
	case object:
		rest := make(object)
		for key, v := range typed {
			if !used[key] {
				rest[key] = v
			}
		}
		if len(rest) > 0 {
			b.selected = append(b.selected, rest)
		}
	default:
		if index == 0 && values != nil {
			b.selected = append(b.selected, values)
		}
	}
	return b, nil
}
