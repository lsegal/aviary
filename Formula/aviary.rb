# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.90'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.90/aviary_v1.0.90_darwin_arm64.tar.gz'
      sha256 '3d76ddc240de04fe7c41282ab54e7b7a3eb22c2ec9597ac5628b444752e3109c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.90/aviary_v1.0.90_darwin_amd64.tar.gz'
      sha256 '029fe387b282189a9be2116e36b67b79e8080a4072b689487e7e2284578e7e74'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.90/aviary_v1.0.90_linux_arm64.tar.gz'
      sha256 '3db6ef2ed8663f7024c653f2b70ca45c4c613f52c64a24c522b626223af41a4f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.90/aviary_v1.0.90_linux_amd64.tar.gz'
      sha256 '759c2aec0c2aef0280c6ce6669952661b3e14f97ab4fe265d3728241745141bf'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
