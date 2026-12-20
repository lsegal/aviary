# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.257'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.257/aviary_v1.0.257_darwin_arm64.tar.gz'
      sha256 'b423279f2d014a380fe1eef0ba35ba7a5601f1b0d543ca6f846a4f25b6fb7888'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.257/aviary_v1.0.257_darwin_amd64.tar.gz'
      sha256 'b34a73ba58560e83c0d602a208c68dc75a44591d00b061827644340c6e48eadb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.257/aviary_v1.0.257_linux_arm64.tar.gz'
      sha256 '056559c4fcc154913365bfbc6e5d422626cfdee81d2fe888a425d7e96093d56c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.257/aviary_v1.0.257_linux_amd64.tar.gz'
      sha256 '1a0702a2cf257955cc0acdff896f51c5543ca7195eac9679df7734f485c45f4b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
