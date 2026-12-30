package bff

import (
	"errors"
	"sync"
	"time"

	"github.com/celsiainternet/elvis/cache"
)

// ErrNoStore: el BFF no tiene dónde guardar las sesiones (Redis sin cargar).
var ErrNoStore = errors.New("bff: store de sesiones no disponible")

/**
* Store: Dónde viven las sesiones y los contadores de límite del BFF (Redis en producción, memoria en pruebas).
**/
type Store interface {
	Get(key string) (string, bool, error)
	Set(key, value string, ttl time.Duration) error
	Incr(key string, ttl time.Duration) (int64, error)
	Delete(key string) error
}

/**
* RedisStore: Store sobre la conexión de elvis/cache (REDIS_HOST); requiere cache.Load antes de usarlo.
**/
type RedisStore struct{}

/**
* NewRedisStore: Crea el store de Redis del BFF.
* @return *RedisStore
**/
func NewRedisStore() *RedisStore {
	return &RedisStore{}
}

/**
* Get: Valor de la llave; false si no existe.
* @param key string
* @return string, bool, error
**/
func (s *RedisStore) Get(key string) (string, bool, error) {
	if !cache.IsLoad() {
		return "", false, ErrNoStore
	}

	value, err := cache.Get(key, "")
	if err != nil {
		return "", false, err
	}

	return value, value != "", nil
}

/**
* Set: Guarda la llave con su vencimiento.
* @param key, value string, ttl time.Duration
* @return error
**/
func (s *RedisStore) Set(key, value string, ttl time.Duration) error {
	if !cache.IsLoad() {
		return ErrNoStore
	}

	return cache.Set(key, value, ttl)
}

/**
* Incr: Suma uno al contador y le pone el vencimiento si es nuevo.
* @param key string, ttl time.Duration
* @return int64, error
**/
func (s *RedisStore) Incr(key string, ttl time.Duration) (int64, error) {
	if !cache.IsLoad() {
		return 0, ErrNoStore
	}

	return cache.Incr(key, ttl), nil
}

/**
* Delete: Borra la llave.
* @param key string
* @return error
**/
func (s *RedisStore) Delete(key string) error {
	if !cache.IsLoad() {
		return ErrNoStore
	}

	_, err := cache.Delete(key)
	return err
}

type memItem struct {
	value   string
	count   int64
	expires time.Time
}

/**
* MemoryStore: Store en memoria con vencimiento, para pruebas y desarrollo local (no se comparte entre réplicas).
**/
type MemoryStore struct {
	mu    sync.Mutex
	items map[string]*memItem
	now   func() time.Time
}

/**
* NewMemoryStore: Crea un store en memoria.
* @return *MemoryStore
**/
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{items: map[string]*memItem{}, now: time.Now}
}

/**
* item: La entrada vigente de la llave, o nil; con mu tomado.
* @param key string
* @return *memItem
**/
func (s *MemoryStore) item(key string) *memItem {
	item, ok := s.items[key]
	if !ok {
		return nil
	}

	if !item.expires.IsZero() && !s.now().Before(item.expires) {
		delete(s.items, key)
		return nil
	}

	return item
}

/**
* Get: Valor de la llave; false si no existe o venció.
* @param key string
* @return string, bool, error
**/
func (s *MemoryStore) Get(key string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item := s.item(key)
	if item == nil {
		return "", false, nil
	}

	return item.value, true, nil
}

/**
* Set: Guarda la llave con su vencimiento (0 = sin vencimiento).
* @param key, value string, ttl time.Duration
* @return error
**/
func (s *MemoryStore) Set(key, value string, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	item := &memItem{value: value}
	if ttl > 0 {
		item.expires = s.now().Add(ttl)
	}
	s.items[key] = item
	return nil
}

/**
* Incr: Suma uno al contador; el vencimiento se fija al crearlo, como en Redis.
* @param key string, ttl time.Duration
* @return int64, error
**/
func (s *MemoryStore) Incr(key string, ttl time.Duration) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item := s.item(key)
	if item == nil {
		item = &memItem{}
		if ttl > 0 {
			item.expires = s.now().Add(ttl)
		}
		s.items[key] = item
	}
	item.count++
	return item.count, nil
}

/**
* Delete: Borra la llave.
* @param key string
* @return error
**/
func (s *MemoryStore) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.items, key)
	return nil
}
