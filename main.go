// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	sdk "github.com/yawaflua/marusya-gemini/pkg/pluginsdk"
	"log"
	"os/exec"
	"sync"
	"time"
)

type controller struct {
	sync.Mutex
	p      *sdk.Plugin
	cfg    config
	cancel context.CancelFunc
	done   chan struct{}
	closed bool
}

func (c *controller) stop() {
	if c.cancel != nil {
		c.cancel()
		<-c.done
		c.cancel = nil
	}
}
func (c *controller) call(_ context.Context, a sdk.Call) (any, error) {
	c.Lock()
	defer c.Unlock()
	if c.closed {
		return nil, fmt.Errorf("плагин завершает работу")
	}
	switch a.String("mode") {
	case "stop":
		c.stop()
		return map[string]any{"status": "Тюнер выключен"}, nil
	case "chromatic":
	default:
		return nil, fmt.Errorf("неизвестный режим")
	}
	panel, err := openPanel("/sys/class/leds", c.cfg)
	if err != nil {
		return nil, err
	}
	if _, err = exec.LookPath("arecord"); err != nil {
		return nil, err
	}
	c.stop()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	c.cancel = cancel
	c.done = make(chan struct{})
	s := session{p: c.p, panel: panel, cfg: c.cfg, capture: startCapture}
	go func() {
		defer close(c.done)
		defer cancel()
		if err := s.run(ctx); err != nil && ctx.Err() == nil {
			log.Printf("Тюнер остановлен: %v", err)
		}
	}()
	return map[string]any{"status": "Запрошен запуск после окончания ответа. Ответь кратко."}, nil
}

func main() {
	p := sdk.New()
	c := controller{p: p, cfg: config{Rotate: true, Fallback: 30}}
	p.OnInit(func(context.Context, sdk.Init) error {
		if err := p.Config(&c.cfg); err != nil {
			return err
		}
		if c.cfg.Fallback < 1 || c.cfg.Fallback > 100 {
			return fmt.Errorf("яркость должна быть от 1 до 100")
		}
		return nil
	})
	p.Tool(sdk.ToolSpec{Name: "guitar_tuner", Description: "Включи гитарный тюнер по просьбе настроить гитару. Он автоматически определяет любую ноту. Не спрашивай про режим или номер струны.", Params: []sdk.Param{
		{Name: "mode", Type: sdk.TypeString, Required: true, Description: "chromatic — включить тюнер, stop — выключить", Enum: []string{"chromatic", "stop"}},
	}}, c.call)
	err := p.Run()
	c.Lock()
	c.closed = true
	c.stop()
	c.Unlock()
	if err != nil {
		log.Print(err)
	}
}
