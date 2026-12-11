package service

import (
	"flag"
	"fmt"
	"os"
	"strconv"
)

const DefaultFileStoragePath = "metrics.json"

func ParseFlags(host *string, pollInterval *int, reportInterval *int, storeInterval *int, fileStoragePath *string, restore *bool, args []string) error {
	fs := flag.NewFlagSet("flagSet", flag.ContinueOnError)

	if host != nil {
		fs.StringVar(host, "a", "localhost:8080", "a - адрес эндпоинта HTTP-сервера (по умолчанию localhost:8080)")
	}

	if pollInterval != nil {
		fs.IntVar(pollInterval, "p", 2, "p - pollInterval — частота опроса метрик из пакета runtime (по умолчанию 2 секунды)")
	}
	if reportInterval != nil {
		fs.IntVar(reportInterval, "r", 10, "r - reportInterval — частота отправки метрик на сервер (по умолчанию 10 секунд)")
	}

	if storeInterval != nil {
		fs.IntVar(storeInterval, "i", 300, "i - storeInterval — интервал сохранения метрик на диск в секундах; 0 — синхронная запись (по умолчанию 300)")
	}
	if fileStoragePath != nil {
		fs.StringVar(fileStoragePath, "f", DefaultFileStoragePath, "f - путь до файла, куда сохраняются текущие значения метрик (по умолчанию metrics.json)")
	}
	if restore != nil {
		fs.BoolVar(restore, "r", false, "r - загружать ли ранее сохранённые значения из файла при старте (по умолчанию false)")
	}

	if reportInterval != nil && restore != nil {
		return fmt.Errorf("конфликт флагов: reportInterval и restore не могут использоваться в одном вызове ParseFlags")
	}

	if err := fs.Parse(args); err != nil {
		return err
	}

	if fs.NArg() > 0 {
		return fmt.Errorf("указаны неизвестные аргументы: %v", fs.Args())
	}

	if err := getEnvVars(host, pollInterval, reportInterval, storeInterval, fileStoragePath, restore); err != nil {
		return fmt.Errorf("ошибка при обработке переменных среды [%v]", err)
	}

	if host != nil {
		if err := ValidateHost(*host); err != nil {
			return fmt.Errorf("неверный хост: %w", err)
		}
	}
	if pollInterval != nil && *pollInterval <= 0 {
		return fmt.Errorf("pollInterval должен быть > 0")
	}
	if reportInterval != nil && *reportInterval <= 0 {
		return fmt.Errorf("reportInterval должен быть > 0")
	}
	if storeInterval != nil && *storeInterval < 0 {
		return fmt.Errorf("storeInterval должен быть >= 0")
	}

	return nil
}

func getEnvVars(host *string, pollInterval *int, reportInterval *int, storeInterval *int, fileStoragePath *string, restore *bool) error {
	if host != nil {
		if val := os.Getenv("ADDRESS"); val != "" {
			*host = val
		}
	}

	if pollInterval != nil {
		if b, val, err := parseEnvDuration("POLL_INTERVAL"); err != nil {
			return err
		} else {
			if b {
				*pollInterval = val
			}
		}
	}

	if reportInterval != nil {
		if b, val, err := parseEnvDuration("REPORT_INTERVAL"); err != nil {
			return err
		} else {
			if b {
				*reportInterval = val
			}
		}
	}

	if storeInterval != nil {
		if ok, n, err := parseEnvInt("STORE_INTERVAL"); err != nil {
			return err
		} else if ok {
			*storeInterval = n
		}
	}

	if fileStoragePath != nil {
		if val := os.Getenv("FILE_STORAGE_PATH"); val != "" {
			*fileStoragePath = val
		}
	}

	if restore != nil {
		if val := os.Getenv("RESTORE"); val != "" {
			b, err := strconv.ParseBool(val)
			if err != nil {
				return fmt.Errorf("RESTORE=%q: ожидалось true/false: %w", val, err)
			}
			*restore = b
		}
	}

	return nil
}

func parseEnvDuration(name string) (bool, int, error) {
	val := os.Getenv(name)
	if val == "" {
		return false, 0, nil
	}
	sec, err := strconv.Atoi(val)
	if err != nil || sec <= 0 {
		return true, 0, fmt.Errorf("%s=%q: %v", name, val, err)
	} else {
		return true, sec, nil
	}
}

func parseEnvInt(name string) (bool, int, error) {
	val := os.Getenv(name)
	if val == "" {
		return false, 0, nil
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		return true, 0, fmt.Errorf("%s=%q: %w", name, val, err)
	}
	return true, n, nil
}
