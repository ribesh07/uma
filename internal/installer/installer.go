package installer

import (
	"context"
	"sync"
)

// containerWorkers is how many images are pulled at the same time
const containerWorkers = 3

// DockerID is the job that container jobs wait for
const DockerID = "docker"

// Job is one thing to install
type Job struct {
	ID        string
	Name      string
	InDocker  bool        // runs as a container, not as a system package
	Installed func() bool // true means there is nothing to do
	Run       func() error
}

// Event tells the screen that a job changed
type Event struct {
	ID     string
	Status Status
	Err    error
}

// Start runs the jobs and reports on the returned channel.
// The channel closes when all work is over. When ctx ends, running jobs
// finish, and the rest stay pending for the next time.
func Start(ctx context.Context, jobs []Job, store *Store) (<-chan Event, error) {
	if err := store.begin(jobs); err != nil {
		return nil, err
	}

	// big enough for every event, so workers never block on a closed screen
	events := make(chan Event, len(jobs)*2)
	packages, containers := split(jobs)
	dockerReady := make(chan struct{})

	var wg sync.WaitGroup

	// package lane: one at a time because the package manager holds a lock
	wg.Go(func() {
		var once sync.Once
		ready := func() { once.Do(func() { close(dockerReady) }) }
		defer ready()

		if !needsDocker(packages) {
			ready()
		}
		for _, job := range packages {
			runJob(ctx, job, store, events)
			if job.ID == DockerID {
				ready()
			}
		}
	})

	// container lane: a few workers share one queue
	queue := make(chan Job, len(containers))
	for _, job := range containers {
		queue <- job
	}
	close(queue)
	for range min(containerWorkers, len(containers)) {
		wg.Go(func() {
			<-dockerReady
			for job := range queue {
				runJob(ctx, job, store, events)
			}
		})
	}

	go func() {
		wg.Wait()
		close(events)
	}()
	return events, nil
}

// runJob does one job and saves each change
func runJob(ctx context.Context, job Job, store *Store, events chan<- Event) {
	// the user asked to stop, keep this one for later
	if ctx.Err() != nil {
		return
	}

	report := func(status Status, err error) {
		store.set(job.ID, status)
		events <- Event{ID: job.ID, Status: status, Err: err}
	}

	if !store.wasCutOff(job.ID) && job.Installed() {
		report(Skipped, nil)
		return
	}
	report(Running, nil)
	if err := job.Run(); err != nil {
		report(Failed, err)
		return
	}
	report(Done, nil)
}

// split separates package jobs from container jobs, docker goes first
func split(jobs []Job) (packages, containers []Job) {
	for _, job := range jobs {
		switch {
		case job.InDocker:
			containers = append(containers, job)
		case job.ID == DockerID:
			packages = append([]Job{job}, packages...)
		default:
			packages = append(packages, job)
		}
	}
	return packages, containers
}

func needsDocker(packages []Job) bool {
	return len(packages) > 0 && packages[0].ID == DockerID
}
