# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.255'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.255/aviary_v1.0.255_darwin_arm64.tar.gz'
      sha256 '65be4b33e60e2c6a2cea195d8ecc22138286e1e70c7328bebf83c36ef5caac11'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.255/aviary_v1.0.255_darwin_amd64.tar.gz'
      sha256 '67b1c926dd3b7fc1cb35f50f1ecc65e2d02729728395f873fb18cd869a1008d5'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.255/aviary_v1.0.255_linux_arm64.tar.gz'
      sha256 '26e5d66eaf49420fe3c10d1d9f5a4726be4046bb96e93c4ffb9446150380a5f9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.255/aviary_v1.0.255_linux_amd64.tar.gz'
      sha256 '0244bf741e7deb40e23b0927af30ef3bbab8b098121f1a9e3fa7c156fefc58c3'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
