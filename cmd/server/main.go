package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/sirupsen/logrus"
	"github.com/stolyarov-aa/yandex-metrics/internal/server"
	"github.com/stolyarov-aa/yandex-metrics/internal/service"
	"github.com/stolyarov-aa/yandex-metrics/internal/storage"
)

func main() {
	host := ""
	storeInterval := 0
	fileStoragePath := ""
	restore := false

	log := logrus.New()
	log.SetFormatter(&logrus.JSONFormatter{})

	err := service.ParseFlags(&host, nil, nil, &storeInterval, &fileStoragePath, &restore, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}

	log.WithFields(logrus.Fields{
		"host":     host,
		"interval": storeInterval,
		"file":     fileStoragePath,
		"restore":  restore,
	}).Info("Параметры запуска")

	store := storage.NewMemStorage()

	file := storage.NewFileStorage(store, fileStoragePath)

	if restore {
		if err := file.Load(); err != nil {
			log.WithError(err).Warn("не удалось восстановить состояние, стартуем с пустым хранилищем")
		} else {
			log.Info("состояние восстановлено из файла")
		}
	}

	srv, err := server.New(host, store, file, storeInterval)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv.Run(ctx)
}
