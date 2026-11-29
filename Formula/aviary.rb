# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.31'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.31/aviary_v1.0.31_darwin_arm64.tar.gz'
      sha256 '80b3576b5b61146e89451435733de9dc75e0ab41f18fab8896ed6d377a05ccd3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.31/aviary_v1.0.31_darwin_amd64.tar.gz'
      sha256 '8760e2277bc06b525c40800aa05da8f3f62c6e2a89dfb217335c04d427c4f39f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.31/aviary_v1.0.31_linux_arm64.tar.gz'
      sha256 '4f5c72c5418bacf0a338155a84cc0e8579fd969808d9504be72527efc3d295ad'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.31/aviary_v1.0.31_linux_amd64.tar.gz'
      sha256 '1f6d256e54cba7d334ced767fbc347cbdaf0cf8d378ce585653371ec0ea2327f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
