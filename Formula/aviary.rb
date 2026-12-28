# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.339'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.339/aviary_v1.0.339_darwin_arm64.tar.gz'
      sha256 'df3c5a83b70dee8e10fc62b5800ffa1f44245c94a1e59a82e7bf6de09ed6e5ae'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.339/aviary_v1.0.339_darwin_amd64.tar.gz'
      sha256 '09989e7bb2e347ab950fee869aeb36d5267334b29e7b9082923c04c2f670de1a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.339/aviary_v1.0.339_linux_arm64.tar.gz'
      sha256 'e3daf56c7f9e950e38b9c7bc037b249ea8e6f3bf900d4f7fb2827bda498d6696'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.339/aviary_v1.0.339_linux_amd64.tar.gz'
      sha256 'd76ba3a8fa4a8563ae857b1b68903c37d915128eb079b0d6ef3ec713ad755c62'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
