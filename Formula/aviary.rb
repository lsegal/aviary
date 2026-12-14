# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.189'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.189/aviary_v1.0.189_darwin_arm64.tar.gz'
      sha256 '39be8dc76968f9cfb3b7aeef644dde89bab4a7cee28f1ceb550912c12e5da599'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.189/aviary_v1.0.189_darwin_amd64.tar.gz'
      sha256 'b98f9855899e258d058067c3c2345e2af8990dcc3a65941e380d5c2a7b33c5ec'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.189/aviary_v1.0.189_linux_arm64.tar.gz'
      sha256 '4a8710b404b12c2fc64cb7de5c74b2cc6a1bce4a97b490017daed932d3715f18'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.189/aviary_v1.0.189_linux_amd64.tar.gz'
      sha256 '00a1c2bbf52e907cb9d4ae3c2e6caf5c2324c1217c3515a745d845e46c0d80ae'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
