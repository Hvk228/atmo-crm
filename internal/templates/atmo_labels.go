package templates

import (
	"context"
	"fmt"
	"strings"

	"github.com/a-h/templ"
)

// atmoLabel localizes known interface labels, never arbitrary customer content or persisted values.
func atmoLabel(value string) string {
	if label, ok := atmoLabels[value]; ok {
		return label
	}
	return value
}

var atmoLabels = map[string]string{
	"FreeFSM": "ATMO CRM", "Dashboard": "Обзор", "Schedule": "Расписание",
	"Customers": "Клиенты", "Customer": "Клиент", "New Customer": "Новый клиент", "Edit Customer": "Редактирование клиента",
	"Jobs": "Заказы", "Job": "Заказ", "New Job": "Новый заказ", "Edit Job": "Редактирование заказа",
	"Users": "Пользователи", "User": "Пользователь", "New User": "Новый пользователь", "Edit User": "Редактирование пользователя",
	"Settings": "Настройки", "Company Setup": "Настройка компании", "Setup": "Первоначальная настройка",
	"Login": "Вход", "Forgot Password": "Восстановление пароля", "Reset Password": "Сброс пароля", "Change Password": "Смена пароля",
	"Preferences": "Личные настройки", "Activity": "История действий", "Tags": "Метки", "Custom Fields": "Дополнительные поля", "Edit Custom Field": "Редактирование поля",
	"Projects": "Проекты", "Project": "Проект", "New Project": "Новый проект", "Edit Project": "Редактирование проекта",
	"Estimates": "Сметы", "Estimate": "Смета", "New Estimate": "Новая смета", "Edit Estimate": "Редактирование сметы",
	"Invoices": "Счета", "Invoice": "Счёт", "New Invoice": "Новый счёт", "Edit Invoice": "Редактирование счёта",
	"Items": "Позиции", "Item": "Позиция", "Timesheets": "Учёт времени", "Timesheet": "Учёт времени", "Edit Time Entry": "Редактирование записи времени",
	"Save": "Сохранить", "Cancel": "Отмена", "Complete Setup": "Завершить настройку",
	"lead": "Новый клиент", "opportunity": "Потенциальный клиент", "customer": "Клиент", "lost": "Неактуальный", "inactive": "Неактивный",
	"residential": "Частное лицо", "commercial": "Организация", "individual": "Частное лицо", "business": "Организация",
	"job": "заказ", "user": "пользователь", "location": "адрес", "contact": "контакт", "project": "проект", "estimate": "смета", "invoice": "счёт", "asset": "оборудование", "company_settings": "настройки компании",
	"created": "создал(а)", "updated": "обновил(а)", "deleted": "удалил(а)", "archived": "архивировал(а)", "changed": "изменил(а)", "scheduled": "запланировал(а)", "rescheduled": "перенёс(ла)", "dispatched": "назначил(а)",
	"attached": "добавил(а)", "detached": "убрал(а)", "uploaded": "загрузил(а)", "added": "добавил(а)", "recorded": "записал(а)", "converted": "преобразовал(а)", "disabled": "отключил(а)", "enabled": "включил(а)", "restored": "восстановил(а)",
	"clocked in": "начал(а) работу", "clocked out": "завершил(а) работу", "logged in": "вошёл(ла)", "logged out": "вышел(ла)",
	"reset password of": "сбросил(а) пароль пользователя", "changed password": "изменил(а) пароль", "resent welcome to": "повторно отправил(а) приглашение пользователю", "invite_accepted": "принял(а) приглашение",
	"completed a subtask on": "выполнил(а) подзадачу в", "uncompleted a subtask on": "снял(а) отметку выполнения подзадачи в", "updated logo for": "обновил(а) логотип для",
	"created an encrypted backup of": "создал(а) зашифрованную резервную копию", "could not create a backup of": "не смог(ла) создать резервную копию",
	"validated an uploaded backup for": "проверил(а) загруженную резервную копию", "could not validate an uploaded backup for": "не смог(ла) проверить резервную копию",
	"started downloading a backup of": "начал(а) скачивание резервной копии", "started restoring": "начал(а) восстановление", "completed restoring": "завершил(а) восстановление", "could not complete restoring": "не смог(ла) завершить восстановление",
}

func atmoRoleLabel(role string) string {
	switch role {
	case "admin":
		return "Руководитель"
	case "dispatcher":
		return "Оператор"
	case "tech", "technician":
		return "Мастер"
	default:
		return role
	}
}

func atmoPageTitle(ctx context.Context) string {
	return atmoLabel(pageTitleFromPath(ctx))
}

// Exact mappings keep opaque diagnostics, names and custom status labels intact.
func atmoMessage(value string) string {
	if label, ok := atmoMessages[value]; ok {
		return label
	}
	var length int
	if n, err := fmt.Sscanf(value, "password must be at least %d characters", &length); err == nil && n == 1 && value == fmt.Sprintf("password must be at least %d characters", length) {
		return fmt.Sprintf("Пароль должен содержать не менее %d символов", length)
	}
	return value
}

var atmoMessages = map[string]string{
	"invalid form": "Проверьте заполнение формы", "Invalid form": "Проверьте заполнение формы",
	"invalid credentials": "Неверная почта или пароль", "Invalid credentials": "Неверная почта или пароль",
	"Invalid or expired reset link":               "Ссылка для сброса пароля недействительна или срок её действия истёк",
	"Invalid or expired invitation":               "Приглашение недействительно или срок его действия истёк",
	"invalid or expired token":                    "Ссылка недействительна или срок её действия истёк",
	"Failed to reset password. Please try again.": "Не удалось сбросить пароль. Попробуйте ещё раз.",
	"Failed to send email. Please try again.":     "Не удалось отправить письмо. Попробуйте ещё раз.",
	"passwords do not match":                      "Пароли не совпадают", "Passwords do not match": "Пароли не совпадают", "password confirmation is required": "Подтвердите пароль",
	"password is required": "Введите пароль", "password must contain an uppercase letter": "Пароль должен содержать заглавную букву",
	"password must contain a lowercase letter": "Пароль должен содержать строчную букву", "password must contain a digit": "Пароль должен содержать цифру",
	"password must contain a special character": "Пароль должен содержать специальный символ",
	"Invalid setup token":                       "Неверный код первоначальной настройки", "invalid setup token": "Неверный код первоначальной настройки",
	"All fields are required": "Заполните все обязательные поля", "all fields are required": "Заполните все обязательные поля",
	"Invalid current password": "Неверный текущий пароль", "Current password is incorrect": "Неверный текущий пароль", "current password is incorrect": "Неверный текущий пароль",
	"Display name is required": "Введите отображаемое имя", "First name is required": "Введите имя", "Name is required": "Введите имя", "Email is required": "Введите электронную почту",
	"Customer created": "Клиент создан", "Customer updated": "Клиент обновлён", "Customer deleted": "Клиент удалён", "Customer archived": "Клиент архивирован", "Customer restored": "Клиент восстановлен",
	"User created": "Пользователь создан", "User updated": "Пользователь обновлён", "User disabled": "Пользователь отключён", "User enabled": "Пользователь включён",
	"Password reset successfully": "Пароль успешно сброшен", "Password changed successfully": "Пароль успешно изменён", "Password updated": "Пароль обновлён", "Account activated": "Учётная запись активирована",
	"Preferences saved": "Личные настройки сохранены", "Settings saved": "Настройки сохранены", "Settings updated": "Настройки обновлены", "Company setup complete": "Настройка компании завершена",
	"Job created": "Заказ создан", "Job updated": "Заказ обновлён", "Job deleted": "Заказ удалён", "Job archived": "Заказ архивирован", "Job restored": "Заказ восстановлен",
	"Welcome email sent": "Приглашение отправлено", "Welcome email resent": "Приглашение отправлено повторно",
	"No scheduled jobs have map coordinates yet.":   "У запланированных заказов пока нет координат на карте.",
	"No scheduled jobs found for the selected day.": "На выбранный день заказов нет.",
	"all fields required":                           "Заполните все обязательные поля", "email already in use": "Эта электронная почта уже используется",
	"current password incorrect": "Неверный текущий пароль", "Password changed": "Пароль изменён", "Password reset": "Пароль сброшен",
	"User toggled": "Состояние пользователя изменено", "Welcome email failed": "Не удалось отправить приглашение",
	"Customer created. Locations and contacts can now be added.":                                                           "Клиент создан. Теперь можно добавить адреса и контакты.",
	"No scheduled jobs are on the selected day.":                                                                           "На выбранный день заказов нет.",
	"Scheduled jobs on the selected day do not have linked locations yet. Add a job location to show them on the map.":     "У заказов на выбранный день пока нет адресов. Добавьте адрес заказа, чтобы показать его на карте.",
	"Scheduled job locations could not be geocoded. Check the configured geocoder URL and server logs.":                    "Не удалось определить координаты адресов. Проверьте настройки геокодирования и журнал сервера.",
	"Scheduled job locations need coordinates. Configure a geocoder URL in Settings > Map, or enter coordinates manually.": "У адресов заказов нет координат. Руководитель может настроить геокодирование или ввести координаты вручную.",
	"Scheduled job locations are waiting for geocoding. Refresh the map to geocode the next location.":                     "Адреса заказов ожидают определения координат. Обновите карту для обработки следующего адреса.",
	"No geocoded scheduled jobs are available yet.":                                                                        "Заказов с определёнными координатами пока нет.",
}

// Calendar presentation only: route parameters and timezone identifiers remain unchanged.
func atmoCalendarText(value string) string {
	return strings.NewReplacer(
		"January", "Январь", "February", "Февраль", "March", "Март", "April", "Апрель", "May", "Май", "June", "Июнь", "July", "Июль", "August", "Август", "September", "Сентябрь", "October", "Октябрь", "November", "Ноябрь", "December", "Декабрь",
		"Sunday", "Воскресенье", "Monday", "Понедельник", "Tuesday", "Вторник", "Wednesday", "Среда", "Thursday", "Четверг", "Friday", "Пятница", "Saturday", "Суббота",
		"Sun", "Вс", "Mon", "Пн", "Tue", "Вт", "Wed", "Ср", "Thu", "Чт", "Fri", "Пт", "Sat", "Сб",
		"Jan", "Янв", "Feb", "Фев", "Mar", "Мар", "Apr", "Апр", "Jun", "Июн", "Jul", "Июл", "Aug", "Авг", "Sep", "Сен", "Oct", "Окт", "Nov", "Ноя", "Dec", "Дек",
	).Replace(value)
}

func atmoScheduleActivityDetail(meta ActivityMetadata) string {
	return strings.ReplaceAll(ScheduleActivityDetail(meta), "assigned to ", "назначен(а): ")
}

func atmoCalendarHandler(ctx context.Context, handler string) templ.ComponentScript {
	if !canAdmin(ctx) {
		return templ.JSUnsafeFuncCall("")
	}
	return templ.JSUnsafeFuncCall(handler)
}

func atmoDashboardWidgetVisible(ctx context.Context, kind string) bool {
	if !canManageOperational(ctx) {
		return kind == "assigned_work"
	}
	switch kind {
	case "customers", "jobs", "today_overview", "recent_activity":
		return true
	default:
		return false
	}
}

func atmoDashboardWidgetTitle(kind string) string {
	switch kind {
	case "customers":
		return "Клиенты"
	case "jobs":
		return "Заказы"
	case "today_overview":
		return "Сегодня"
	case "recent_activity":
		return "Последние заказы"
	case "assigned_work":
		return "Мои заказы"
	default:
		return atmoLabel(kind)
	}
}

func atmoDashboardWidgetDescription(kind string) string {
	switch kind {
	case "customers":
		return "Количество клиентов и динамика за последние месяцы."
	case "jobs":
		return "Количество заказов и просроченная работа."
	case "today_overview":
		return "Новые клиенты, заказы и выполнение работы за сегодня."
	case "recent_activity":
		return "Последние созданные заказы."
	case "assigned_work":
		return "Быстрый переход к назначенным вам заказам."
	default:
		return ""
	}
}

func atmoActivityEntityURL(ctx context.Context, entityURL string) string {
	if getUser(ctx) != nil && !canManageOperational(ctx) {
		if !strings.HasPrefix(entityURL, "/jobs/") && !strings.HasPrefix(entityURL, "/schedule") {
			return ""
		}
	}
	return entityURL
}
