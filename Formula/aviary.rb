# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.19'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.19/aviary_v1.0.19_darwin_arm64.tar.gz'
      sha256 '9e2b5a76f6e7c558d2aa94a05a0bc3a1ca1a213ebc4e70e835fb37f6dd8e3d42'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.19/aviary_v1.0.19_darwin_amd64.tar.gz'
      sha256 '2660fd7a6c53e1231722994054e2e865fa709b245c730758fadb5f610d694e3f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.19/aviary_v1.0.19_linux_arm64.tar.gz'
      sha256 '681abde637c3d6c0dfa9231fd3d2847ad8d81187a08226911279bed176301986'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.19/aviary_v1.0.19_linux_amd64.tar.gz'
      sha256 '2134fc7c4707843fbd4cbed675ea1bb5fdc08d791eb910a13129e6b4f3908473'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
