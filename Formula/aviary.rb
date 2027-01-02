# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.372'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.372/aviary_v1.0.372_darwin_arm64.tar.gz'
      sha256 '7f76498d3c3462ed82df879d4f53c4634bf9e77efbf8ef9ef3e271a59f0f7581'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.372/aviary_v1.0.372_darwin_amd64.tar.gz'
      sha256 '42cbfa3b6c3d58cb662496412599ca7eb7524b378ad908f76fc501e4ad04cf46'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.372/aviary_v1.0.372_linux_arm64.tar.gz'
      sha256 '3591cb700fdbb1c5d9d5ea2c1ecf2add5633c72016b831d4a2233687ba7807af'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.372/aviary_v1.0.372_linux_amd64.tar.gz'
      sha256 '22d291ffdfe42cb91faec74430e2ceafb06dc46f39619f6153653a4a2b7fdbd4'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
