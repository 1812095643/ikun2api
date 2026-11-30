package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/MACOS-DO/sub4api/internal/service"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func runSupervisor() error {
	binary, e := os.Executable()
	if e != nil {
		return e
	}
	binary, e = filepath.EvalSymlinks(binary)
	if e != nil {
		return e
	}
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(signals)
	for {
		child := exec.Command(binary, "--serve-child")
		child.Env = append(os.Environ(), "IKUN_SUPERVISED_CHILD=1")
		child.Stdin = os.Stdin
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		j, jerr := service.ReadUpgradeJournal(binary)
		if jerr != nil && !os.IsNotExist(jerr) {
			return jerr
		}
		if j != nil {
			h, e := service.UpgradeFileHash(binary)
			if e != nil {
				return e
			}
			if h == j.PreviousSHA256 {
				// The process stopped after recording intent but before atomic swap.
				if err := os.Remove(service.UpgradeJournalPath(binary)); err != nil {
					return err
				}
				_ = os.Remove(service.UpgradeJournalPath(binary) + ".ready")
				log.Println("Interrupted before executable swap; continuing the previous version")
				continue
			}
			if h != j.CandidateSHA256 {
				return fmt.Errorf("candidate executable no longer matches upgrade journal")
			}
			if _, err := os.Stat(filepath.Join(j.BackupDirectory, "COMPLETE")); err != nil {
				hash, err := service.UpgradeFileHash(j.PreviousBinary)
				if err != nil || hash != j.PreviousSHA256 {
					return fmt.Errorf("previous executable integrity check failed")
				}
				backupCtx, backupCancel := context.WithTimeout(context.Background(), 30*time.Minute)
				command := exec.CommandContext(backupCtx, j.PreviousBinary, "--upgrade-backup-dir", j.BackupDirectory)
				command.Env = os.Environ()
				log.Printf("Upgrade snapshot started: %s", j.BackupDirectory)
				output, backupErr := command.CombinedOutput()
				backupCancel()
				if len(output) > 0 {
					_, _ = os.Stderr.Write(output)
				}
				if backupErr != nil {
					detail := strings.TrimSpace(string(output))
					if len(detail) > 2048 {
						detail = detail[len(detail)-2048:]
					}
					reason := fmt.Sprintf("升级备份未完成，候选版本尚未启动：%v；%s", backupErr, detail)
					if err := restorePreviousExecutable(binary, j, reason); err != nil {
						return err
					}
					log.Println("Snapshot failed; previous executable restored before candidate startup")
					continue
				}
				log.Printf("Upgrade snapshot completed: %s", j.BackupDirectory)
			}
		}
		if e := child.Start(); e != nil {
			if j != nil {
				return restoreSupervisedUpgrade(binary, j)
			}
			return e
		}
		done := make(chan error, 1)
		go func() { done <- child.Wait() }()
		tick := time.NewTicker(250 * time.Millisecond)
		deadline := time.Now().Add(3 * time.Minute)
		stopped := false
		failed := false
		for !stopped {
			select {
			case <-signals:
				_ = child.Process.Signal(syscall.SIGTERM)
				select {
				case <-done:
				case <-time.After(15 * time.Second):
					_ = child.Process.Kill()
					<-done
				}
				tick.Stop()
				return nil
			case <-done:
				stopped = true
				failed = j != nil
			case <-tick.C:
				if j == nil {
					continue
				}
				b, e := os.ReadFile(service.UpgradeJournalPath(binary) + ".ready")
				var ready struct {
					PID int    `json:"pid"`
					SHA string `json:"sha256"`
				}
				if e == nil && json.Unmarshal(b, &ready) == nil && ready.PID == child.Process.Pid && ready.SHA == j.CandidateSHA256 {
					_ = os.Remove(service.UpgradeJournalPath(binary))
					_ = os.Remove(service.UpgradeJournalPath(binary) + ".ready")
					j = nil
					log.Println("Upgrade startup confirmed; recovery snapshot retained")
				} else if time.Now().After(deadline) {
					_ = child.Process.Signal(syscall.SIGTERM)
					select {
					case <-done:
					case <-time.After(15 * time.Second):
						_ = child.Process.Kill()
						<-done
					}
					failed = true
					stopped = true
				}
			}
		}
		tick.Stop()
		if failed {
			if e := restoreSupervisedUpgrade(binary, j); e != nil {
				return e
			}
		}
		select {
		case <-signals:
			return nil
		case <-time.After(time.Second):
		}
	}
}
func restoreSupervisedUpgrade(binary string, j *service.UpgradeJournal) error {
	hash, e := service.UpgradeFileHash(j.PreviousBinary)
	if e != nil || hash != j.PreviousSHA256 {
		return fmt.Errorf("previous executable integrity check failed")
	}
	if _, e = os.Stat(filepath.Join(j.BackupDirectory, "COMPLETE")); e != nil {
		return fmt.Errorf("recovery snapshot incomplete")
	}
	log.Println("New version failed startup; restoring the pre-update database and executable")
	command := exec.Command(j.PreviousBinary, "--upgrade-restore-file", filepath.Join(j.BackupDirectory, "database.sql"))
	command.Env = os.Environ()
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if e = command.Run(); e != nil {
		return fmt.Errorf("database recovery failed; service remains stopped")
	}
	return restorePreviousExecutable(binary, j, "新版程序启动未通过，已恢复升级前的程序与数据。")
}
func restorePreviousExecutable(binary string, j *service.UpgradeJournal, reason string) error {
	data, e := os.ReadFile(j.PreviousBinary)
	if e != nil {
		return e
	}
	temp := binary + ".restoring"
	if e = os.WriteFile(temp, data, 0755); e != nil {
		return e
	}
	if e = os.Rename(temp, binary); e != nil {
		return e
	}
	if e = os.Remove(service.UpgradeJournalPath(binary)); e != nil {
		return e
	}
	_ = os.Remove(service.UpgradeJournalPath(binary) + ".ready")
	b, _ := json.Marshal(map[string]any{"phase": "failed", "error": reason, "active": false})
	_ = os.WriteFile(binary+".upgrade-result.json", b, 0600)
	return nil
}
