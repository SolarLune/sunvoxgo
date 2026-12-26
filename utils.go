package sunvoxgo

import (
	"math/rand"
)

// Represents an action to be taken at an undetermined time in the future.
// Commands given to the Sunvox engine are issued through goroutines so as not to stall the calling thread,
// returning Futures to optionally retrieve the result or error associated with a command.
type Future struct {
	function func() any
	finished bool

	resultChan chan any
	result     any
}

func newFuture(f func() any) *Future {
	return &Future{
		resultChan: make(chan any, 1),
		function:   f,
	}
}

func (f *Future) Error() error {

	f.getResultChannelValue()

	if err, ok := f.result.(error); f.finished && ok {
		return err
	}

	return nil
}

func (f *Future) Result() any {

	f.getResultChannelValue()

	if res, ok := f.result.(error); f.finished && !ok {
		return res
	}

	return nil
}

func (f *Future) Finished() bool {

	f.getResultChannelValue()

	return f.finished
}

func (f *Future) getResultChannelValue() {
	if len(f.resultChan) > 0 {
		f.result = <-f.resultChan
		f.finished = true
	}
}

func (f *Future) WaitToFinish() {
	for {
		f.getResultChannelValue()
		if f.finished {
			return
		}
		// time.Sleep(time.Millisecond / 10)
	}
}

type VolumeFade struct {
	startVolume float32
	endVolume   float32
	duration    float32

	Channel *Channel
	percent float32
}

func NewVolumeFade(start, end, seconds float32, channel *Channel) *VolumeFade {

	if start < 0 {
		start, _ = channel.Volume()
	}

	if end < 0 {
		end, _ = channel.Volume()
	}

	return &VolumeFade{
		startVolume: start,
		endVolume:   end,
		duration:    seconds,

		Channel: channel,
	}
}

func (f *VolumeFade) Restart() {
	f.percent = 0
}

func (f *VolumeFade) Update(dt float32) (float32, bool) {

	f.percent += dt / f.duration

	if f.percent > 1 {
		f.percent = 1
	}

	if f.percent < 0 {
		f.percent = 0
	}

	targetVolume := f.startVolume + (f.percent * (f.endVolume - f.startVolume))

	if f.Channel.IsValid() {
		f.Channel.SetVolume(targetVolume)
	}

	if f.percent >= 1 && f.endVolume <= 0 {
		f.Channel.Stop()
	}

	return targetVolume, f.percent >= 1
}

type ControllerFade struct {
	start    int
	end      int
	duration float32

	Module     *Module
	Controller int

	percent float32
}

func NewControllerFade(start, end int, seconds float32, module *Module, controller int) *ControllerFade {

	if start < 0 {
		v, _ := module.ControllerValue(controller)
		start = v
	}

	if end < 0 {
		v, _ := module.ControllerValue(controller)
		end = v
	}

	return &ControllerFade{
		start:    start,
		end:      end,
		duration: seconds,

		Module:     module,
		Controller: controller,
	}
}

func (f *ControllerFade) Restart() {
	f.percent = 0
}

func (f *ControllerFade) Update(dt float32) (int, bool) {

	f.percent += dt / f.duration

	if f.percent > 1 {
		f.percent = 1
	}

	if f.percent < 0 {
		f.percent = 0
	}

	targetValue := int(float32(f.start) + (f.percent * (float32(f.end) - float32(f.start))))

	if f.Module.IsValid() {
		f.Module.SetControllerValue(f.Controller, targetValue)
	}

	return targetValue, f.percent >= 1
}

// cache is used to cache some relevant properties (pattern line number, for example) so we don't have to call the sunvox function to get that function unless it's necessary.
type cache map[int]map[string]any

func newCache() cache {
	return cache{}
}

func (c *cache) Get(index int, accessor string) any {

	if !cacheData {
		return nil
	}

	if _, ok := (*c)[index]; !ok {
		(*c)[index] = map[string]any{}
	}
	return (*c)[index][accessor]
}

func (c *cache) Set(index int, accessor string, value any) {

	if !cacheData {
		return
	}

	if _, ok := (*c)[index]; !ok {
		(*c)[index] = map[string]any{}
	}
	(*c)[index][accessor] = value
}

func (c *cache) Clear() {
	clear((*c))
}

func (c *cache) Delete(index int) {
	clear((*c)[index])
}

// When enabled, some data will be cached when retrieved. This is good for performance, but I'll need to either make it possible to disable / invalidate the cache, or invalidate
// the cache when making some function calls, like modifying pattern size.
var cacheData = true

const values = "abcdefghijklmnopqrstuvwxyz0123456789"

func randomString(length int) string {
	out := []byte{}
	for i := 0; i < length; i++ {
		out = append(out, values[rand.Intn(len(values))])
	}
	return string(out)
}
