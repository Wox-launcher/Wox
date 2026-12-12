package shell

import (
	"context"
	"fmt"
	"strings"
	"time"
	"wox/database"
	"wox/util"

	"gorm.io/gorm"
)

// ShellHistory represents a shell command execution history record.
type ShellHistory struct {
	ID               string `gorm:"primaryKey"`
	SessionID        string `gorm:"not null;index"`
	Title            string `gorm:"index"`
	Command          string `gorm:"not null;index"`
	Interpreter      string `gorm:"not null"`
	WorkingDirectory string `gorm:"type:text"`
	Background       bool   `gorm:"not null;default:false"`
	OutputSummary    string `gorm:"type:text"`
	OutputPath       string `gorm:"type:text"`
	ExitCode         int
	Status           string // running, completed, failed, killed
	StartTime        int64  `gorm:"not null;index"`
	EndTime          int64
	Duration         int64 // Duration in milliseconds
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ShellHistoryManager manages shell command history in database.
type ShellHistoryManager struct {
	db *gorm.DB
}

// NewShellHistoryManager creates a new shell history manager.
func NewShellHistoryManager() *ShellHistoryManager {
	return &ShellHistoryManager{
		db: database.GetDB(),
	}
}

// Init initializes the shell history table.
func (m *ShellHistoryManager) Init(ctx context.Context) error {
	migrator := m.db.Migrator()

	// No backward compatibility is required for shell history.
	// If required columns are missing in existing table, recreate it with new schema.
	if migrator.HasTable(&ShellHistory{}) {
		requiredColumns := []string{"session_id", "output_summary", "output_path"}
		var missingColumns []string
		for _, column := range requiredColumns {
			if !migrator.HasColumn(&ShellHistory{}, column) {
				missingColumns = append(missingColumns, column)
			}
		}
		if len(missingColumns) > 0 {
			util.GetLogger().Warn(ctx, fmt.Sprintf("shell history schema missing columns %v, recreating table", missingColumns))
			if dropErr := migrator.DropTable(&ShellHistory{}); dropErr != nil {
				return fmt.Errorf("failed to recreate shell history table: %w", dropErr)
			}
		}
	}

	err := m.db.AutoMigrate(&ShellHistory{})
	if err != nil {
		return fmt.Errorf("failed to migrate shell history table: %w", err)
	}
	return nil
}

// Create creates a new shell history record.
func (m *ShellHistoryManager) Create(ctx context.Context, record *ShellHistory) error {
	return m.db.WithContext(ctx).Create(record).Error
}

// Update updates an existing shell history record.
func (m *ShellHistoryManager) Update(ctx context.Context, record *ShellHistory) error {
	return m.db.WithContext(ctx).Save(record).Error
}

// UpdateOutputSummary updates lightweight summary fields.
func (m *ShellHistoryManager) UpdateOutputSummary(ctx context.Context, id string, summary string, outputPath string) error {
	return m.db.WithContext(ctx).Model(&ShellHistory{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"output_summary": summary,
			"output_path":    outputPath,
		}).Error
}

// CompleteCommand updates final status, timing, and rendered VT output summary in one write.
func (m *ShellHistoryManager) CompleteCommand(ctx context.Context, id string, status string, exitCode int, endTime int64, duration int64, outputSummary string) error {
	return m.db.WithContext(ctx).Model(&ShellHistory{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":         status,
			"exit_code":      exitCode,
			"end_time":       endTime,
			"duration":       duration,
			"output_summary": outputSummary,
		}).Error
}

// UpdateStatus updates the status and related fields.
func (m *ShellHistoryManager) UpdateStatus(ctx context.Context, id string, status string, exitCode int, endTime int64, duration int64) error {
	return m.db.WithContext(ctx).Model(&ShellHistory{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":    status,
			"exit_code": exitCode,
			"end_time":  endTime,
			"duration":  duration,
		}).Error
}

// ResetForReexecute resets an existing record to a fresh running state for re-execution.
func (m *ShellHistoryManager) ResetForReexecute(ctx context.Context, id string, sessionID string, title string, command string, interpreter string, workingDirectory string, startTime int64, outputPath string) error {
	return m.db.WithContext(ctx).Model(&ShellHistory{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"status":            "running",
			"exit_code":         0,
			"session_id":        sessionID,
			"output_summary":    "",
			"output_path":       outputPath,
			"start_time":        startTime,
			"end_time":          0,
			"duration":          0,
			"title":             title,
			"command":           command,
			"interpreter":       interpreter,
			"working_directory": workingDirectory,
			"background":        false,
		}).Error
}

// GetByID retrieves a shell history record by ID.
func (m *ShellHistoryManager) GetByID(ctx context.Context, id string) (*ShellHistory, error) {
	var record ShellHistory
	err := m.db.WithContext(ctx).Where("id = ?", id).First(&record).Error
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// GetBySessionID retrieves a shell history record by session ID.
func (m *ShellHistoryManager) GetBySessionID(ctx context.Context, sessionID string) (*ShellHistory, error) {
	var record ShellHistory
	err := m.db.WithContext(ctx).Where("session_id = ?", sessionID).First(&record).Error
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// List retrieves shell history records with pagination.
func (m *ShellHistoryManager) List(ctx context.Context, limit int, offset int) ([]ShellHistory, error) {
	var records []ShellHistory
	err := m.db.WithContext(ctx).
		Order("start_time DESC").
		Limit(limit).
		Offset(offset).
		Find(&records).Error
	return records, err
}

// SearchHistory searches shell history by command or title (case-insensitive).
func (m *ShellHistoryManager) SearchHistory(ctx context.Context, keyword string, limit int) ([]*ShellHistory, error) {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if keyword == "" {
		return m.GetRecentHistory(ctx, limit)
	}
	pattern := "%" + keyword + "%"
	var histories []*ShellHistory
	err := m.db.WithContext(ctx).
		Where("LOWER(command) LIKE ? OR LOWER(title) LIKE ?", pattern, pattern).
		Order("start_time DESC").
		Limit(limit).
		Find(&histories).Error
	return histories, err
}

// Delete deletes a shell history record by ID.
func (m *ShellHistoryManager) Delete(ctx context.Context, id string) error {
	return m.db.WithContext(ctx).Delete(&ShellHistory{}, "id = ?", id).Error
}

// DeleteBySessionID deletes a shell history record by session ID.
func (m *ShellHistoryManager) DeleteBySessionID(ctx context.Context, sessionID string) error {
	return m.db.WithContext(ctx).Delete(&ShellHistory{}, "session_id = ?", sessionID).Error
}

// EnforceMaxCount ensures the total number of records doesn't exceed maxCount.
func (m *ShellHistoryManager) EnforceMaxCount(ctx context.Context, maxCount int) (int64, error) {
	var totalCount int64
	err := m.db.WithContext(ctx).Model(&ShellHistory{}).Count(&totalCount).Error
	if err != nil {
		return 0, err
	}

	if totalCount <= int64(maxCount) {
		return 0, nil
	}

	var idsToDelete []string
	deleteCount := int(totalCount) - maxCount
	err = m.db.WithContext(ctx).
		Model(&ShellHistory{}).
		Order("start_time ASC").
		Limit(deleteCount).
		Pluck("id", &idsToDelete).Error
	if err != nil {
		return 0, err
	}

	result := m.db.WithContext(ctx).
		Where("id IN ?", idsToDelete).
		Delete(&ShellHistory{})
	return result.RowsAffected, result.Error
}

// GetRecentHistory gets recent history records with full details.
func (m *ShellHistoryManager) GetRecentHistory(ctx context.Context, limit int) ([]*ShellHistory, error) {
	var histories []*ShellHistory
	err := m.db.WithContext(ctx).
		Order("start_time DESC").
		Limit(limit).
		Find(&histories).Error
	return histories, err
}

// GetLatestCommandRun returns the newest history entry for a saved command identity.
func (m *ShellHistoryManager) GetLatestCommandRun(ctx context.Context, title string, interpreter string, workingDirectory string) (*ShellHistory, error) {
	var history ShellHistory
	err := m.db.WithContext(ctx).
		Where("title = ? AND interpreter = ? AND working_directory = ?", title, interpreter, workingDirectory).
		Order("start_time DESC").
		First(&history).Error
	if err != nil {
		return nil, err
	}
	return &history, nil
}
