package host

import "github.com/inhere/suga/internal/personal"

// wireTasks connects the background tasks to the Inbox: a task end wakes an idle
// session (OpenOptions.TaskWake), and the notices the next turn takes are
// collected here and worded by personal.TaskNoticeText.
func (s *Session) wireTasks() {
	o := s.opts
	if o.Tasks == nil {
		return
	}
	var taskPending func() bool
	if o.TaskWake != nil {
		taskPending = func() bool { return o.Tasks.HasNotices(s.id) }
	}
	s.inbox.SetTasks(o.TaskWake, func() string {
		infos := o.Tasks.TakeNotices(s.id)
		if len(infos) == 0 {
			return ""
		}
		if o.OnTaskNotices != nil {
			o.OnTaskNotices(infos)
		}
		return personal.TaskNoticeText(infos)
	}, taskPending)
}
