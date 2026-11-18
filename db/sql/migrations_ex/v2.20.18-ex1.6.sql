create table `global_secret_storage_secret_project` (
 `id` integer primary key{{ if .Mysql }} auto_increment{{ else }} autoincrement{{ end }},
 `storage_id` int not null, `project_id` int not null,
 `scope_project` varchar(255) not null, `scope_environment` varchar(64) not null default '',
 `scope_path` varchar(1024) not null default '',
 `unattended` {{ if .Postgresql }}boolean not null default false{{ else }}integer not null default 0{{ end }},
 foreign key (`storage_id`) references `global_secret_storage`(`id`) on delete cascade,
 foreign key (`project_id`) references `project`(`id`) on delete cascade
);
create index `global_secret_storage_secret_project__project`
 on `global_secret_storage_secret_project` (`project_id`, `storage_id`);
create table `project__environment_storage_secret` (
 `id` integer primary key{{ if .Mysql }} auto_increment{{ else }} autoincrement{{ end }},
 `project_id` int not null, `environment_id` int not null,
 `name` varchar(128) not null, `target` varchar(8) not null,
 `reference` varchar(2048) not null,
 unique (`environment_id`, `name`),
 foreign key (`project_id`) references `project`(`id`) on delete cascade,
 foreign key (`environment_id`) references `project__environment`(`id`) on delete cascade
);
