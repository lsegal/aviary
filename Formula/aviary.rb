# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.182'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.182/aviary_v1.0.182_darwin_arm64.tar.gz'
      sha256 '5b63f9c4dd628fa9d4fdd4a5e05041acc4271f6ca55d9f3c57fe92899ca1e6f8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.182/aviary_v1.0.182_darwin_amd64.tar.gz'
      sha256 'b7a75a3e115c86c85d2d39d109668ac65450402ab8519bac4525f19ac15a2c60'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.182/aviary_v1.0.182_linux_arm64.tar.gz'
      sha256 '3e74733f8c45cc9bce98734f844997f8b0cb76b7c10434378a9a1efc11457a81'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.182/aviary_v1.0.182_linux_amd64.tar.gz'
      sha256 '9fb6b25244196261084fc5b63d8bc0d171a4beeb7911c87e1cd67d94321f51fb'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
