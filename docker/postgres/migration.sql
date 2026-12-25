create table if not exists skud_request
(
    id               bigserial PRIMARY KEY,
    action_date_time timestamp(0) not null,
    action_type      smallint     not null,
    created_at       timestamp(0) not null
);

comment on column skud_request.action_date_time is 'Дата-время входа/выхода';
comment on column skud_request.action_type is 'Тип действия: вход/выход';

create table if not exists person_messages_log
(
    person_messages_log_id bigserial primary key,
    message_type           varchar(10),
    message_status         integer,
    date_send              timestamp with time zone not null,
    created                timestamp with time zone not null,
    deleted                boolean default false    not null
);

create table if not exists protocol
(
    protocol_id           bigserial primary key,
    protocol_type_id      integer,
    created               timestamp with time zone  not null,
    deleted               boolean default false     not null
);

create table if not exists cash_control_machine_task
(
    ccm_task_id          bigserial primary key,
    ccm_task_type        varchar(50)                not null,
    ccm_task_status      varchar(50)                not null,
    ccm_result_code      integer,
    reference_ccm_id     integer,
    completed            timestamp with time zone,
    created              timestamp with time zone   not null,
    deleted              boolean      default false not null
);

CREATE TABLE if not exists person_bill (
    created             timestamp with time zone NOT NULL,
    deleted             boolean NOT NULL DEFAULT false,
    is_deleted          boolean NOT NULL DEFAULT false
);
