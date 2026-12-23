export opaque type Email = Email String

export
make (name, host) = Email "${name}@${host}"

export
text (Email t) = t
