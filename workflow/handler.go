package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/celsiainternet/elvis/cache"
	"github.com/celsiainternet/elvis/et"
	"github.com/celsiainternet/elvis/event"
	"github.com/celsiainternet/elvis/instances"
	"github.com/celsiainternet/elvis/logs"
	"github.com/celsiainternet/elvis/response"
	"github.com/go-chi/chi"
)

var workFlows *WorkFlows

var eventOnce sync.Once

/**
* init: Solo crea el registro de flujos en memoria. No conecta a NATS ni a Redis
* (antes hacía event.Load() y panic si NATS no respondía, F-113); la conexión se
* hace en Load o, de forma perezosa, en el primer evento que publica el paquete.
**/
func init() {
	workFlows = newWorkFlows()
}

/**
* Load: Conecta a NATS (event.Load, idempotente) y a Redis (cache.Load) y registra el store de instancias.
* Los servicios deben llamarlo al arrancar; devuelve el error de conexión en vez de hacer panic.
* @param store instances.Store
* @return error
**/
func Load(store instances.Store) error {
	_, err := event.Load()
	if err != nil {
		return err
	}

	_, err = cache.Load()
	if err != nil {
		return err
	}

	if store != nil {
		SetGetInstance(store.Get)
		SetSetInstance(store.Set)
	}

	return nil
}

/**
* publish: Publica un evento del paquete. Si nadie ha conectado NATS (ni Load ni event.Load del servicio),
* intenta conectar una sola vez; si falla lo registra en el log y el evento se descarta
* (event.Publish no hace nada sin conexión), igual que cuando NATS no está.
* Cubre a los servicios que definen flujos en init() o no llaman Load (p. ej. octopus/api),
* que antes dependían de la conexión que hacía el init() de este paquete.
* @param channel string, data et.Json
* @return error
**/
func publish(channel string, data et.Json) error {
	eventOnce.Do(func() {
		if event.HealthCheck() {
			return
		}

		_, err := event.Load()
		if err != nil {
			logs.Logf(packageName, MSG_EVENT_NOT_CONNECTED, err.Error())
		}
	})

	return event.Publish(channel, data)
}

/**
* HealthCheck
* @return bool
**/
func HealthCheck() bool {
	if workFlows == nil {
		return false
	}

	return workFlows.healthCheck()
}

/**
* New
* @param tag, version, name, description string, fn FnContext, createdBy string
* @return *Flow
**/
func New(tag, version, name, description string, fn FnContext, stop bool, createdBy string) *Flow {
	if workFlows == nil {
		logs.Panic(MSG_WORKFLOWS_NOT_LOAD)
		return nil
	}

	return workFlows.newFlow(tag, version, name, description, fn, stop, createdBy)
}

/**
* Run
* @param instanceId, tag string, step int, tags et.Json, ctx et.Json, createdBy string
* @return et.Json, error
**/
func Run(instanceId, tag string, step int, tags et.Json, ctx et.Json, createdBy string) (et.Json, error) {
	if workFlows == nil {
		return et.Json{}, errors.New(MSG_WORKFLOWS_NOT_LOAD)
	}

	return workFlows.runInstance(instanceId, tag, step, tags, ctx, createdBy)
}

/**
* RunOne
* @param tag string, step int, ctx et.Json, createdBy string
* @return et.Json, error
**/
func RunOne(tag string, step int, ctx et.Json, createdBy string) (et.Json, error) {
	return Run("", tag, step, et.Json{}, ctx, createdBy)
}

/**
* Reset
* @param instanceId, updatedBy string
* @return error
**/
func Reset(instanceId, updatedBy string) error {
	if workFlows == nil {
		return errors.New(MSG_WORKFLOWS_NOT_LOAD)
	}

	return workFlows.resetInstance(instanceId, updatedBy)
}

/**
* Rollback
* @param instanceId, updatedBy string
* @return et.Json, error
**/
func Rollback(instanceId, updatedBy string) (et.Json, error) {
	if workFlows == nil {
		return et.Json{}, errors.New(MSG_WORKFLOWS_NOT_LOAD)
	}

	return workFlows.rollback(instanceId, updatedBy)
}

/**
* Stop
* @param instanceId, updatedBy string
* @return error
**/
func Stop(instanceId, updatedBy string) error {
	if workFlows == nil {
		return errors.New(MSG_WORKFLOWS_NOT_LOAD)
	}

	return workFlows.stop(instanceId, updatedBy)
}

/**
* SetStatus
* @param instanceId, status, updatedBy string
* @return FlowStatus, error
**/
func Status(instanceId, status, updatedBy string) (string, error) {
	if workFlows == nil {
		return "", errors.New(MSG_WORKFLOWS_NOT_LOAD)
	}

	if _, ok := FlowStatusList[FlowStatus(status)]; !ok {
		return "", fmt.Errorf("status %s no es valido", status)
	}

	inst, err := workFlows.loadInstance(instanceId, "")
	if err != nil {
		return "", err
	}

	inst.setStatus(FlowStatus(status))
	return status, nil
}

/**
* DeleteFlow
* @param tag string
* @return (bool, error)
**/
func DeleteFlow(tag string) (bool, error) {
	if workFlows == nil {
		return false, errors.New(MSG_WORKFLOWS_NOT_LOAD)
	}

	return workFlows.deleteFlow(tag), nil
}

/**
* GetInstance
* @param instanceId string
* @return (*Instance, error)
**/
func GetInstance(instanceId string) (*Instance, error) {
	if workFlows == nil {
		return nil, errors.New(MSG_WORKFLOWS_NOT_LOAD)
	}

	inst, err := workFlows.loadInstance(instanceId, "")
	if err != nil {
		return nil, err
	}

	return inst, nil
}

/**
* DeleteInstance
* @param instanceId string
* @return error
**/
func DeleteInstance(instanceId string) error {
	if workFlows == nil {
		return errors.New(MSG_WORKFLOWS_NOT_LOAD)
	}

	delete(workFlows.Instances, instanceId)
	return nil
}

/**
* HttpGet
* @param w http.ResponseWriter, r *http.Request
**/
func HttpGet(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var instance *Instance
	exists, err := getInstance(id, &instance)
	if err != nil {
		response.HTTPError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	if !exists {
		response.ITEM(w, r, http.StatusNotFound, et.Item{
			Ok:     true,
			Result: et.Json{"message": "instance not found"},
		})
		return
	}

	response.ITEM(w, r, http.StatusOK, et.Item{
		Ok:     true,
		Result: instance.ToJson(),
	})
}

/**
* HttpGetInstance
* @param w http.ResponseWriter, r *http.Request
**/
func HttpState(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var instance *Instance
	exists, err := getInstance(id, &instance)
	if err != nil {
		response.HTTPError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	if !exists {
		response.ITEM(w, r, http.StatusNotFound, et.Item{
			Ok:     true,
			Result: et.Json{"message": "instance not found"},
		})
		return
	}

	body, err := response.GetBody(r)
	if err != nil {
		response.HTTPError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	status := body.Str("status")
	err = instance.setStatus(FlowStatus(status))
	if err != nil {
		response.HTTPError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	response.ITEM(w, r, http.StatusOK, et.Item{
		Ok:     true,
		Result: instance.ToJson(),
	})
}

/**
* HttpGetInstance
* @param w http.ResponseWriter, r *http.Request
**/
func HttpSetParams(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var instance *Instance
	exists, err := getInstance(id, &instance)
	if err != nil {
		response.HTTPError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	if !exists {
		response.ITEM(w, r, http.StatusNotFound, et.Item{
			Ok:     true,
			Result: et.Json{"message": "instance not found"},
		})
		return
	}

	body, err := response.GetBody(r)
	if err != nil {
		response.HTTPError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	jsonData := instance.ToJson()
	for k, v := range body {
		keys := strings.Split(k, "->")
		jsonData.SetNested(keys, v)
	}

	bt := jsonData.ToByte()
	err = json.Unmarshal(bt, &instance)
	if err != nil {
		response.HTTPError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	response.ITEM(w, r, http.StatusOK, et.Item{
		Ok:     true,
		Result: instance.ToJson(),
	})
}
