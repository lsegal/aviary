# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.57'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.57/aviary_v1.0.57_darwin_arm64.tar.gz'
      sha256 '702c01c7690024bf4fa30e5ab6f2e58d78849602e9c343fdb0e224350a73352a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.57/aviary_v1.0.57_darwin_amd64.tar.gz'
      sha256 '79f19153c753d03680fe3600f9040c6748af89424df05414c96b13b036370e68'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.57/aviary_v1.0.57_linux_arm64.tar.gz'
      sha256 'cce775d1c4501138483448660545d35862e4d7260bb853c67a682d801449b1b6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.57/aviary_v1.0.57_linux_amd64.tar.gz'
      sha256 'f5233e4e19e8e5fb22a67c1db063654cff760c32ddcc202271913c385625aee1'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
