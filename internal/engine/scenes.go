package engine

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/tunnel"
)

type scene struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Trigger string `json:"trigger"`
	Mode    string `json:"mode"`
	Group   string `json:"group"`
	Node    string `json:"node"`
}

type sceneState struct {
	Kind    string `json:"kind"`
	Last    string `json:"last"`
	Skipped bool   `json:"skipped"`
	Paused  bool   `json:"paused"`
}

func validScene(s scene) bool {
	switch s.Trigger {
	case "manual", "startup", "wifi", "wired", "cellular":
	default:
		return false
	}
	return (s.Mode == "rule" || s.Mode == "global") && s.Name != "" && strings.TrimSpace(s.Name) == s.Name && utf8.RuneCountInString(s.Name) <= 32 && strings.IndexFunc(s.Name, unicode.IsControl) < 0 &&
		(s.Group == "") == (s.Node == "") && len(s.Group) <= 512 && len(s.Node) <= 512 && (s.Mode != "global" || s.Group == "" || s.Group == "GLOBAL")
}

var errScene = errors.New("请检查场景名称、模式和触发条件")

func (e *Engine) sceneTarget(p Profile, s scene) (outboundgroup.SelectAble, string, error) {
	if s.Group == "" {
		return nil, "", nil
	}
	if p.watch(s.Group) != nil {
		return nil, "", errors.New("该策略组已开启智能选路，请选择其他组或仅切换模式")
	}
	if e.active != nil {
		if proxy := e.active.Proxies[s.Group]; proxy != nil {
			sel, ok := proxy.Adapter().(outboundgroup.SelectAble)
			group, isGroup := proxy.Adapter().(outboundgroup.ProxyGroup)
			if ok && isGroup {
				for _, n := range group.Proxies() {
					if n.Name() == s.Node && eligible(n) {
						return sel, group.Now(), nil
					}
				}
			}
		}
	}
	return nil, "", errors.New("场景节点不可用，请启动代理并重新选择远程节点")
}

// Validate the complete action before changing either field. Revert the
// selector on a catalog write failure, as with a manual node selection.
func (e *Engine) runScene(p Profile, s scene) error {
	if !validScene(s) || p.ID != e.profiles.Current {
		return errScene
	}
	if e.active == nil || e.linkDown {
		return errors.New("请在代理已连接且网络可用时应用场景")
	}
	sel, old, err := e.sceneTarget(p, s)
	if err != nil {
		return err
	}
	if sel != nil {
		if err = sel.Set(s.Node); err != nil {
			return errScene
		}
		p.selectNode(s.Group, s.Node)
	}
	var undo func()
	if s.Mode == "global" && sel == nil {
		undo, err = e.globalForMode(p)
		if err != nil {
			return err
		}
	}
	if p.Mode != s.Mode || sel != nil && e.profiles.active().Selected[s.Group] != s.Node {
		p.Mode = s.Mode
		if err = e.save(p); err != nil {
			if undo != nil {
				undo()
			}
			if sel != nil {
				_ = sel.Set(old)
			}
			return err
		}
	}
	e.cancelDiagnosis()
	tunnel.SetMode(tunnel.ModeMapping[s.Mode])
	e.sceneState.Last = s.ID
	e.sceneState.Skipped = false
	e.events.add("info", "网络", "已应用网络场景")
	return nil
}
func (e *Engine) triggerScene(trigger string) {
	if !e.library || e.active == nil || e.linkDown || e.sceneState.Paused || trigger == "" {
		return
	}
	p := e.profiles.active()
	for _, s := range e.profiles.Scenes[p.ID] {
		if s.Trigger != trigger {
			continue
		}
		if err := e.runScene(p, s); err != nil {
			e.sceneState.Last = s.ID
			e.sceneState.Skipped = true
			e.events.add("warn", "网络", "网络场景不可用，保留当前设置")
		}
		return
	}
}
func (e *Engine) sceneAction(r Request, p Profile) (any, error) {
	if p.ID == "" || p.ID != r.ID {
		return nil, errChangedCatalog
	}
	c := e.profiles
	list := slices.Clone(c.Scenes[p.ID])
	idx := slices.IndexFunc(list, func(s scene) bool { return s.ID == r.Scene.ID })
	switch r.Action {
	case "scenePause":
		if e.active == nil {
			return nil, errScene
		}
		e.sceneState.Paused = r.Enabled
		return e.state(p), nil
	case "sceneApply":
		if idx < 0 || !r.Enabled {
			return nil, errChangedCatalog
		}
		if err := e.runScene(p, list[idx]); err != nil {
			return nil, err
		}
		return e.state(e.profiles.active()), nil
	case "sceneDelete":
		if idx < 0 {
			return nil, errChangedCatalog
		}
		list = slices.Delete(list, idx, idx+1)
	case "sceneSave":
		s := r.Scene
		if !validScene(s) || s.Trigger != "manual" && !r.Enabled {
			return nil, errScene
		}
		if s.ID != "" && idx < 0 {
			return nil, errChangedCatalog
		}
		if idx < 0 && len(list) >= 8 {
			return nil, errors.New("每份配置最多保存 8 个场景")
		}
		for i, existing := range list {
			if i != idx && (s.Name == existing.Name || s.Trigger != "manual" && s.Trigger == existing.Trigger) {
				return nil, errors.New("场景重名或该自动触发条件已被使用")
			}
		}
		if _, _, err := e.sceneTarget(p, s); err != nil {
			return nil, err
		}
		// Replacing the ID makes stale Apply and Edit requests fail closed.
		s.ID = newID()
		if idx < 0 {
			list = append(list, s)
		} else {
			list[idx] = s
		}
	default:
		return nil, errScene
	}
	c.Scenes = maps.Clone(c.Scenes)
	if c.Scenes == nil {
		c.Scenes = map[string][]scene{}
	}
	if len(list) == 0 {
		delete(c.Scenes, p.ID)
	} else {
		c.Scenes[p.ID] = list
	}
	if err := e.commit(c); err != nil {
		return nil, err
	}
	if r.Scene.ID == e.sceneState.Last {
		e.sceneState.Last = ""
		e.sceneState.Skipped = false
	}
	return e.state(p), nil
}

// Native-only input. Unknown and ambiguous transports never match a scene.
func (e *Engine) SetTransport(session uint64, kind string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active == nil || e.linkDown || (!e.mobile && (session == 0 || session != e.session.Starts)) {
		return
	}
	switch kind {
	case "wifi", "cellular", "wired":
	default:
		kind = ""
	}
	if kind == e.sceneState.Kind {
		return
	}
	e.sceneState.Kind = kind
	e.triggerScene(kind)
}
